package site

import (
	"fmt"
	"os"
	"strings"
	"time"

	"wpdev/internal/ddev"
	"wpdev/internal/output"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
	"wpdev/internal/versions"
)

func printCreateUsage() {
	output.Usage(
		"Usage: wpdev site create <slug> [flags]",
		"",
		"Any flag left out is prompted for interactively, in this order:",
		"  title -> php -> wp -> db -> webserver -> elasticsearch -> redis -> phpmyadmin -> xdebug -> media-proxy",
		"",
		"Flags:",
		"  --title <text>                  Site title",
		"  --php <version>                 PHP version",
		"  --wp <version>                  WordPress version",
		"  --db <type:version>             e.g. mysql:8.0, mariadb:10.11",
		"  --webserver <nginx-fpm|apache-fpm>",
		"  --admin-user <name>             default: admin",
		"  --admin-email <email>           default: admin@<slug>.ddev.site",
		"  --admin-password <pass>         default: randomly generated",
		"  --media-proxy <url>             production domain to fall back to for missing uploads",
		"  --elasticsearch / --no-elasticsearch    default: no",
		"  --redis / --no-redis                    default: no",
		"  --phpmyadmin / --no-phpmyadmin           default: yes",
		"  --xdebug / --no-xdebug                   default: yes",
		"  -y, --yes                       skip all prompts, use defaults for anything not passed as a flag",
		"",
		"Example:",
		"  wpdev site create myblog --php 8.3 --wp 6.7 --redis -y",
	)
}

func create(args []string) error {
	var slug, php, wp, db, webserver, title, adminUser, adminEmail, adminPass, mediaProxy string
	var yes bool
	var elasticsearch, redis, phpmyadmin, xdebug *bool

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

	dir := siteDir(slug)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("a site directory already exists at %s", dir)
	}

	phpOpts, err := versions.PHP()
	if err != nil {
		return err
	}
	wpOpts, err := versions.WordPress()
	if err != nil {
		return err
	}
	dbOpts := versions.DB()
	webOpts := versions.Webserver()

	// Prompt order:
	// 1. Site title
	// 2. PHP version
	// 3. WordPress version
	// 4. Database
	// 5. Webserver
	// 6. Elasticsearch (default no)
	// 7. Redis (default no)
	// 8. phpMyAdmin (default yes)
	// 9. XDebug (default yes)
	// 10. Media proxy URL (default skip)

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

	php, err = resolve(php, "PHP version", phpOpts, yes, phpOpts[0])
	if err != nil {
		return err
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

	useElasticsearch := resolveBool(elasticsearch, "Do you want Elasticsearch?", yes, false)
	useRedis := resolveBool(redis, "Do you want Redis?", yes, false)
	usePHPMyAdmin := resolveBool(phpmyadmin, "Do you want phpMyAdmin?", yes, true)
	useXDebug := resolveBool(xdebug, "Do you want XDebug?", yes, true)

	if mediaProxy == "" && !yes {
		var err error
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
		adminUser = "admin"
	}
	if adminEmail == "" {
		adminEmail = "admin@" + slug + ".ddev.site"
	}
	if adminPass == "" {
		adminPass = generatePassword(16)
	}

	fmt.Printf("Creating %q (php=%s wp=%s db=%s webserver=%s)...\n", slug, php, wp, db, webserver)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	if err := ddev.Run(dir, "config",
		"--project-type=wordpress",
		"--project-name="+slug,
		"--php-version="+php,
		"--webserver-type="+webserver,
		"--database="+db,
		fmt.Sprintf("--xdebug-enabled=%t", useXDebug),
	); err != nil {
		return err
	}
	if err := ddev.Run(dir, "start"); err != nil {
		return err
	}
	if err := ddev.Run(dir, "wp", "core", "download", "--version="+wp, "--force"); err != nil {
		return err
	}
	if err := ddev.Run(dir, "wp", "config", "create",
		"--dbname=db", "--dbuser=db", "--dbpass=db", "--dbhost=db", "--force",
	); err != nil {
		return err
	}
	if err := ddev.Run(dir, "wp", "core", "install",
		"--url=https://"+slug+".ddev.site",
		"--title="+title,
		"--admin_user="+adminUser,
		"--admin_password="+adminPass,
		"--admin_email="+adminEmail,
	); err != nil {
		return err
	}

	if usePHPMyAdmin {
		fmt.Println("Adding phpMyAdmin...")
		if err := ddev.Run(dir, "add-on", "get", "ddev/ddev-phpmyadmin"); err != nil {
			output.Warn("could not add phpMyAdmin: %v", err)
			usePHPMyAdmin = false
		}
	}
	if useRedis {
		fmt.Println("Adding Redis...")
		if err := ddev.Run(dir, "add-on", "get", "ddev/ddev-redis"); err != nil {
			output.Warn("could not add Redis: %v", err)
			useRedis = false
		}
	}
	if useElasticsearch {
		fmt.Println("Adding Elasticsearch...")
		if err := ddev.Run(dir, "add-on", "get", "ddev/ddev-elasticsearch"); err != nil {
			output.Warn("could not add Elasticsearch: %v", err)
			useElasticsearch = false
		}
	}
	if usePHPMyAdmin || useRedis || useElasticsearch {
		if err := ddev.Run(dir, "restart"); err != nil {
			output.Warn("restart after adding add-ons failed: %v", err)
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

	printSiteInfo(dir, m)

	return nil
}