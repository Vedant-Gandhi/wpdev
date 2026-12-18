package site

import (
	"fmt"
	"os"
	"strings"
	"time"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
)

func printCreateUsage() {
	output.Usage(
		"Usage: wpdev site create <slug> [flags]",
		"",
		"Any flag left out is prompted for interactively, in this order:",
		"  title -> php -> wp -> db -> webserver -> multisite -> elasticsearch -> redis -> phpmyadmin -> xdebug -> media-proxy",
		"",
		"Flags:",
		"  --title <text>                  Site title",
		"  --php <version>                 PHP version",
		"  --wp <version>                  WordPress version",
		"  --db <type:version>             e.g. mysql:8.0, mariadb:10.11",
		"  --webserver <nginx-fpm|apache-fpm>",
		"  --admin-user <name>             default: wpdev",
		"  --admin-email <email>           default: wpdev@<slug>.ddev.site",
		"  --admin-password <pass>         default: randomly generated",
		"  --media-proxy <url>             production domain to fall back to for missing uploads",
		"  --multisite / --no-multisite            default: no",
		"  --multisite-type <subdomain|subdirectory>  default: subdomain, implies --multisite",
		"  --elasticsearch / --no-elasticsearch    default: no",
		"  --redis / --no-redis                    default: no",
		"  --phpmyadmin / --no-phpmyadmin           default: yes",
		"  --xdebug / --no-xdebug                   default: yes",
		"  -y, --yes                       skip all prompts, use defaults for anything not passed as a flag",
		"",
		"Example:",
		"  wpdev site create myblog --php 8.3 --wp 6.7 --redis -y",
		"  wpdev site create mynetwork --multisite -y",
	)
}

func create(args []string, env Environment, v Versions) (err error) {
	var slug, php, wp, db, webserver, title, adminUser, adminEmail, adminPass, mediaProxy, networkType string
	var yes bool
	var multisite, elasticsearch, redis, phpmyadmin, xdebug *bool

	i := 0
	for i < len(args) {
		var err error
		switch args[i] {
		case "--php":
			php, i, err = nextArg(args, i)
		case "--wp":
			wp, i, err = nextArg(args, i)
		case "--db":
			db, i, err = nextArg(args, i)
		case "--webserver":
			webserver, i, err = nextArg(args, i)
		case "--title":
			title, i, err = nextArg(args, i)
		case "--admin-user":
			adminUser, i, err = nextArg(args, i)
		case "--admin-email":
			adminEmail, i, err = nextArg(args, i)
		case "--admin-password":
			adminPass, i, err = nextArg(args, i)
		case "--media-proxy":
			mediaProxy, i, err = nextArg(args, i)
		case "--multisite":
			multisite = boolPtr(true)
		case "--no-multisite":
			multisite = boolPtr(false)
		case "--multisite-type":
			networkType, i, err = nextArg(args, i)
		case "-y", "--yes":
			yes = true
		case "--elasticsearch":
			elasticsearch = boolPtr(true)
		case "--no-elasticsearch":
			elasticsearch = boolPtr(false)
		case "--redis":
			redis = boolPtr(true)
		case "--no-redis":
			redis = boolPtr(false)
		case "--phpmyadmin":
			phpmyadmin = boolPtr(true)
		case "--no-phpmyadmin":
			phpmyadmin = boolPtr(false)
		case "--xdebug":
			xdebug = boolPtr(true)
		case "--no-xdebug":
			xdebug = boolPtr(false)
		default:
			if !strings.HasPrefix(args[i], "-") {
				slug = args[i]
			} else {
				printCreateUsage()
				fmt.Printf("\nUnrecognized flag: %s\n", args[i])
				return nil
			}
		}
		if err != nil {
			return err
		}
		i++
	}

	if slug == "" {
		printCreateUsage()
		return nil
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}

	if err := env.Ready(); err != nil {
		return err
	}
	if err := requireFreeSlug(slug, env); err != nil {
		return err
	}
	if networkType != "" {
		if err := validate.InList(networkType, project.NetworkTypes); err != nil {
			return err
		}
		if multisite != nil && !*multisite {
			return fmt.Errorf("--multisite-type can't be used with --no-multisite")
		}
		multisite = boolPtr(true)
	}
	dir := siteDir(slug)

	buildablePHP, err := v.BuildablePHP(env)
	if err != nil {
		return err
	}
	wpOpts, err := v.WordPress()
	if err != nil {
		return err
	}
	dbOpts := v.DB()
	webOpts := v.Webserver()

	if title == "" {
		if yes {
			title = slug
		} else {
			title, err = prompt.AskText("Site title", slug)
			if err != nil {
				return err
			}
		}
	}

	// --php takes any version that can be built, while the picker only offers a short list.
	if php != "" {
		if err := validate.InList(php, buildablePHP); err != nil {
			return err
		}
	} else {
		choices := v.PHPChoices(buildablePHP)
		php, err = resolve(php, "PHP version", choices, yes, choices[0])
		if err != nil {
			return err
		}
	}
	wp, err = resolve(wp, "WordPress version", wpOpts, yes, wpOpts[0])
	if err != nil {
		return err
	}

	db, err = resolve(db, "Database", dbOpts, yes, dbOpts[0])
	if err != nil {
		return err
	}
	webserver, err = resolve(webserver, "Webserver", webOpts, yes, webOpts[0])
	if err != nil {
		return err
	}

	if resolveBool(multisite, "Do you want Multisite?", yes, false) {
		networkType, err = resolve(networkType, "Multisite type", project.NetworkTypes, yes, project.Subdomain)
		if err != nil {
			return err
		}
	}

	useElasticsearch := resolveBool(elasticsearch, "Do you want Elasticsearch?", yes, false)
	useRedis := resolveBool(redis, "Do you want Redis?", yes, false)
	usePHPMyAdmin := resolveBool(phpmyadmin, "Do you want phpMyAdmin?", yes, true)
	useXDebug := resolveBool(xdebug, "Do you want XDebug?", yes, true)

	if mediaProxy == "" && !yes {
		mediaProxy, err = prompt.AskText("Media proxy URL (production domain to fall back to for missing uploads, blank to skip)", "")
		if err != nil {
			return err
		}
	}
	mediaProxy = strings.TrimSpace(mediaProxy)
	if mediaProxy != "" {
		if err := validateMediaProxyURL(mediaProxy); err != nil {
			return err
		}
	}

	if adminUser == "" {
		adminUser = "wpdev"
	}
	if adminEmail == "" {
		adminEmail = "wpdev@" + slug + ".ddev.site"
	}
	if adminPass == "" {
		adminPass = generatePassword(16)
	}

	kind := ""
	var hostnames []string
	if networkType != "" {
		kind = " multisite=" + networkType
	}
	if networkType == project.Subdomain {
		hostnames = []string{"*." + slug}
	}
	fmt.Printf("Creating %q (php=%s wp=%s db=%s webserver=%s%s)...\n", slug, php, wp, db, webserver, kind)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	installed := false
	defer func() {
		if err != nil && !installed {
			discardPartialSite(dir, env)
		}
	}()

	if err := env.Configure(dir, ddev.ConfigureOptions{
		ProjectName:   slug,
		PHPVersion:    php,
		WebserverType: webserver,
		Database:      db,
		XDebugEnabled: useXDebug,

		AdditionalHostnames: hostnames,
	}); err != nil {
		return err
	}
	if err := env.Start(dir); err != nil {
		return err
	}
	if err := env.WP(dir, []string{"core", "download", "--version=" + wp, "--force"}); err != nil {
		return err
	}
	// We leave wp-config.php to ddev, so WordPress follows whichever port it actually got.
	status, err := env.Status(dir)
	if err != nil {
		return err
	}
	if status.PrimaryURL == "" {
		return fmt.Errorf("ddev did not report a URL for %q", slug)
	}
	installArgs := []string{
		"--title=" + title,
		"--admin_user=" + adminUser,
		"--admin_password=" + adminPass,
		"--admin_email=" + adminEmail,
	}
	if networkType == "" {
		err = env.WP(dir, append([]string{"core", "install", "--url=" + status.PrimaryURL}, installArgs...))
	} else {
		err = installNetwork(env, dir, networkType, status.PrimaryURL, installArgs)
		if err == nil {
			err = writeNetworkFiles(dir, networkType, webserver)
		}
	}
	if err != nil {
		return err
	}
	installed = true // the site works now, so keep it even if something below fails on failures are warnings, the site works

	if usePHPMyAdmin {
		fmt.Println("Adding phpMyAdmin...")
		if err := env.AddOn(dir, "ddev/ddev-phpmyadmin"); err != nil {
			output.Warn("could not add phpMyAdmin: %v", err)
			usePHPMyAdmin = false
		}
	}
	if useRedis {
		fmt.Println("Adding Redis...")
		if err := env.AddOn(dir, "ddev/ddev-redis"); err != nil {
			output.Warn("could not add Redis: %v", err)
			useRedis = false
		}
	}
	if useElasticsearch {
		fmt.Println("Adding Elasticsearch...")
		if err := env.AddOn(dir, "ddev/ddev-elasticsearch"); err != nil {
			output.Warn("could not add Elasticsearch: %v", err)
			useElasticsearch = false
		}
	}
	// nginx only picks up new rewrite rules on a restart.
	if usePHPMyAdmin || useRedis || useElasticsearch || networkType == project.Subdirectory {
		if err := env.Restart(dir); err != nil {
			output.Warn("restart failed: %v", err)
		}
	}

	if mediaProxy != "" {
		fmt.Println("Setting up media proxy...")
		if err := writeMediaProxyPlugin(dir, mediaProxy); err != nil {
			output.Warn("could not set up media proxy: %v", err)
			mediaProxy = ""
		}
	}

	m := meta{
		Slug:          slug,
		Title:         title,
		AdminUser:     adminUser,
		AdminPassword: adminPass,
		AdminEmail:    adminEmail,
		Elasticsearch: useElasticsearch,
		Redis:         useRedis,
		PHPMyAdmin:    usePHPMyAdmin,
		XDebug:        useXDebug,
		MediaProxy:    mediaProxy,
		CreatedAt:     time.Now(),
	}
	if err := saveMeta(dir, m); err != nil {
		output.Warn("could not save site metadata: %v", err)
	}

	printSiteInfo(dir, m, env)

	return nil
}
