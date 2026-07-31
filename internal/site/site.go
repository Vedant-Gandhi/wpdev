package site

import (
	crand "crypto/rand"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wpdev/internal/ddev"
	"wpdev/internal/output"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
	"wpdev/internal/versions"
)

//go:embed templates/media-proxy.php
var templatesFS embed.FS

// meta is what we persist per-site so `site list` can show credentials
// and service URLs again later without re-deriving anything.
type meta struct {
	Slug          string    `json:"slug"`
	Title         string    `json:"title"`
	AdminUser     string    `json:"admin_user"`
	AdminPassword string    `json:"admin_password"`
	AdminEmail    string    `json:"admin_email"`
	Elasticsearch bool      `json:"elasticsearch"`
	Redis         bool      `json:"redis"`
	PHPMyAdmin    bool      `json:"phpmyadmin"`
	XDebug        bool      `json:"xdebug"`
	MediaProxy    string    `json:"media_proxy,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

const metaFileName = ".wpdev-meta.json"

func sitesRoot() string {
	if v := os.Getenv("WPDEV_SITES_ROOT"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	root := filepath.Join(home, "wpdev-sites")
	os.MkdirAll(root, 0o755)
	return root
}

func siteDir(slug string) string {
	return filepath.Join(sitesRoot(), slug)
}

func requireProject(slug string) (string, error) {
	dir := siteDir(slug)
	if _, err := os.Stat(filepath.Join(dir, ".ddev")); err != nil {
		return "", fmt.Errorf("no ddev project found for slug %q at %s", slug, dir)
	}
	return dir, nil
}

func saveMeta(dir string, m meta) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, metaFileName), data, 0o600)
}

func loadMeta(dir string) (*meta, error) {
	data, err := os.ReadFile(filepath.Join(dir, metaFileName))
	if err != nil {
		return nil, err
	}
	var m meta
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// Run dispatches `wpdev site <subcommand>`.
func Run(args []string) error {
	if len(args) == 0 {
		fmt.Println("usage: wpdev site <create|list|start|stop|delete|ssh|exec|wp|login|db|media-proxy> ...")
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "create":
		return create(rest)
	case "list":
		return list()
	case "start":
		return startStop(rest, "start")
	case "stop":
		return startStop(rest, "stop")
	case "delete":
		return del(rest)
	case "ssh":
		return sshInto(rest)
	case "exec":
		return execIn(rest)
	case "wp":
		return wpCli(rest)
	case "login":
		return login(rest)
	case "db":
		return dbCmd(rest)
	case "media-proxy":
		return mediaProxyCmd(rest)
	default:
		return fmt.Errorf("unknown site subcommand %q", sub)
	}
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
				return fmt.Errorf("unknown flag %q", args[i])
			}
		}
		if err != nil {
			return err
		}
		i++
	}

	if slug == "" {
		return fmt.Errorf("usage: wpdev site create <slug> [flags]")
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

// login generates a one-time magic login URL (no password needed) using
// the wp-cli/login-command package — the same trick VIP CLI's login
// shortcut relies on. The package is installed on first use per-project.
func login(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site login <slug> [--user <username>]")
	}
	var slug, user string
	i := 0
	for i < len(args) {
		var err error
		switch args[i] {
		case "--user":
			user, i, err = nextArg(args, i)
			if err != nil {
				return err
			}
		default:
			if !strings.HasPrefix(args[i], "-") {
				slug = args[i]
			}
		}
		i++
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	if user == "" {
		if m, err := loadMeta(dir); err == nil && m.AdminUser != "" {
			user = m.AdminUser
		} else {
			user = "admin"
		}
	}

	// Installing an already-installed package is a harmless no-op error in
	// wp-cli, so we don't treat a failure here as fatal — just try the
	// login command next regardless.
	_ = ddev.Run(dir, "wp", "package", "install", "wp-cli/login-command")

	// "--" stops wp-cli from parsing `user` as a flag if it happens to
	// start with a dash.
	url, err := ddev.Output(dir, "wp", "login", "create", "--url-only", "--", user)
	if err != nil {
		return fmt.Errorf("could not generate login link (is wp-cli/login-command installed?): %w", err)
	}
	url = strings.TrimSpace(url)

	output.Success("one-time login link for %q (%s)", slug, user)
	fmt.Println("  " + url)
	return nil
}

// dbCmd dispatches `wpdev site db <import|export>`.
func dbCmd(args []string) error {
	if len(args) == 0 {
		fmt.Println("usage: wpdev site db <import|export> <slug> ...")
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "import":
		return dbImport(rest)
	case "export":
		return dbExport(rest)
	default:
		return fmt.Errorf("unknown db subcommand %q", sub)
	}
}

// dbImport imports a database dump into a site. The source can be a local
// file path or an http(s) URL — URLs are downloaded to a temp file first.
// If --search-replace old,new is given, a wp search-replace is run across
// all tables immediately after the import.
func dbImport(args []string) error {
	var slug, source, searchReplace string
	i := 0
	for i < len(args) {
		var err error
		switch args[i] {
		case "--search-replace":
			searchReplace, i, err = nextArg(args, i)
			if err != nil {
				return err
			}
		default:
			if !strings.HasPrefix(args[i], "-") {
				if slug == "" {
					slug = args[i]
				} else {
					source = args[i]
				}
			} else {
				return fmt.Errorf("unknown flag %q", args[i])
			}
		}
		i++
	}
	if slug == "" || source == "" {
		return fmt.Errorf("usage: wpdev site db import <slug> <path-or-url> [--search-replace old,new]")
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}

	var searchFrom, searchTo string
	if searchReplace != "" {
		parts := strings.SplitN(searchReplace, ",", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return fmt.Errorf("--search-replace requires both a search and a replace value, e.g. --search-replace old.example.com,new.example.com")
		}
		searchFrom, searchTo = parts[0], parts[1]
	}

	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	localPath := source
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		fmt.Println("Downloading database dump...")
		localPath, err = downloadToTemp(source)
		if err != nil {
			return fmt.Errorf("failed to download %s: %w", source, err)
		}
		defer os.Remove(localPath)
	} else {
		if _, err := os.Stat(localPath); err != nil {
			return fmt.Errorf("no file found at %s", localPath)
		}
	}

	fmt.Println("Importing database...")
	if err := ddev.Run(dir, "import-db", "--src="+localPath); err != nil {
		return err
	}

	if searchReplace != "" {
		fmt.Println("Running search-replace...")
		// "--" stops wp-cli from parsing searchFrom/searchTo as flags if
		// either happens to start with a dash.
		if err := ddev.Run(dir, "wp", "search-replace", "--all-tables", "--precise", "--", searchFrom, searchTo); err != nil {
			return err
		}
	}

	output.Success("database imported into %q", slug)
	return nil
}

// downloadToTemp fetches a URL to a temp file, preserving the source's
// extension (.sql, .sql.gz, .tar.gz, ...) so ddev can detect the format.
func downloadToTemp(url string) (string, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %s", resp.Status)
	}

	ext := filepath.Ext(url)
	if strings.Contains(url, ".sql.gz") {
		ext = ".sql.gz"
	} else if strings.Contains(url, ".tar.gz") {
		ext = ".tar.gz"
	}
	if ext == "" {
		ext = ".sql"
	}

	f, err := os.CreateTemp("", "wpdev-import-*"+ext)
	if err != nil {
		return "", err
	}
	defer f.Close()

	if _, err := io.Copy(f, resp.Body); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// dbExport exports a site's database to a local file. Defaults to
// <slug>-<timestamp>.sql.gz in the current directory if no path is given.
func dbExport(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site db export <slug> [output-path]")
	}
	slug := args[0]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	outPath := ""
	if len(args) > 1 {
		outPath = args[1]
	} else {
		outPath = fmt.Sprintf("%s-%s.sql.gz", slug, time.Now().Format("20060102-150405"))
	}

	fmt.Println("Exporting database...")
	if err := ddev.Run(dir, "export-db", "--file="+outPath); err != nil {
		return err
	}

	output.Success("database exported to %s", outPath)
	return nil
}

// mediaProxyCmd dispatches `wpdev site media-proxy <set|show|remove>`.
func mediaProxyCmd(args []string) error {
	if len(args) == 0 {
		fmt.Println("usage: wpdev site media-proxy <set|show|remove> <slug> [url]")
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "set":
		return mediaProxySet(rest)
	case "show":
		return mediaProxyShow(rest)
	case "remove":
		return mediaProxyRemove(rest)
	default:
		return fmt.Errorf("unknown media-proxy subcommand %q", sub)
	}
}

func mediaProxySet(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: wpdev site media-proxy set <slug> <url>")
	}
	slug, url := args[0], args[1]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	if err := validateMediaProxyURL(url); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	if err := writeMediaProxyPlugin(dir, url); err != nil {
		return err
	}

	m, err := loadMeta(dir)
	if err != nil {
		m = &meta{Slug: slug}
	}
	m.MediaProxy = url
	if err := saveMeta(dir, *m); err != nil {
		output.Warn("could not save site metadata: %v", err)
	}

	output.Success("media proxy for %q set to %s", slug, url)
	return nil
}

func mediaProxyShow(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site media-proxy show <slug>")
	}
	slug := args[0]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	m, err := loadMeta(dir)
	if err != nil || m.MediaProxy == "" {
		fmt.Printf("No media proxy configured for %q\n", slug)
		return nil
	}
	fmt.Printf("Media proxy for %q: %s\n", slug, m.MediaProxy)
	return nil
}

func mediaProxyRemove(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site media-proxy remove <slug>")
	}
	slug := args[0]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	if err := removeMediaProxyPlugin(dir); err != nil {
		return err
	}

	m, err := loadMeta(dir)
	if err == nil {
		m.MediaProxy = ""
		if err := saveMeta(dir, *m); err != nil {
			output.Warn("could not save site metadata: %v", err)
		}
	}

	output.Success("media proxy removed from %q", slug)
	return nil
}

func validateMediaProxyURL(url string) error {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("invalid media proxy URL %q — must start with http:// or https://", url)
	}
	return nil
}

const mediaProxyFileName = "wpdev-media-proxy.php"

// writeMediaProxyPlugin drops a small mu-plugin into the site that
// transparently falls back to a remote (typically production) domain for
// any upload that doesn't exist on disk locally — so large media libraries
// don't need to be synced down just to develop. It rewrites URLs WordPress
// itself generates (media library, content, srcset) and also 302-redirects
// any direct hit that 404s under /wp-content/uploads/, so hardcoded or
// hotlinked image URLs fall back too. Works identically under nginx-fpm
// and apache-fpm since it's pure PHP, no webserver config needed.
func writeMediaProxyPlugin(dir, proxyURL string) error {
	muDir := filepath.Join(dir, "wp-content", "mu-plugins")
	if err := os.MkdirAll(muDir, 0o755); err != nil {
		return fmt.Errorf("could not create mu-plugins dir: %w", err)
	}
	tmpl, err := templatesFS.ReadFile("templates/" + mediaProxyFileName)
	if err != nil {
		return fmt.Errorf("could not read embedded media-proxy template: %w", err)
	}
	content := strings.ReplaceAll(string(tmpl), "{{PROXY_URL}}", strings.TrimRight(proxyURL, "/"))
	path := filepath.Join(muDir, mediaProxyFileName)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("could not write mu-plugin: %w", err)
	}
	return nil
}

func removeMediaProxyPlugin(dir string) error {
	path := filepath.Join(dir, "wp-content", "mu-plugins", mediaProxyFileName)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("could not remove mu-plugin: %w", err)
	}
	return nil
}

func boolPtr(b bool) *bool { return &b }

// nextArg returns args[i+1] along with the advanced index, erroring instead
// of panicking if the flag at args[i] has no following value.
func nextArg(args []string, i int) (string, int, error) {
	if i+1 >= len(args) {
		return "", i, fmt.Errorf("flag %q requires a value", args[i])
	}
	return args[i+1], i + 1, nil
}

// resolveBool resolves a tri-state --flag/--no-flag pair against an
// explicit flag value, --yes (uses def), or an interactive prompt.
func resolveBool(flagVal *bool, label string, yes bool, def bool) bool {
	if flagVal != nil {
		return *flagVal
	}
	if yes {
		return def
	}
	return prompt.ConfirmDefault(label, def)
}

func resolve(current, label string, opts []string, yes bool, defaultVal string) (string, error) {
	if current != "" {
		if err := validate.InList(current, opts); err != nil {
			return "", err
		}
		return current, nil
	}
	if yes {
		return defaultVal, nil
	}
	return prompt.SelectOne(label, opts)
}

// printSiteInfo prints the site URL, mailpit/phpMyAdmin URLs, and admin
// credentials right after creation, and is reused by `site list` per-site.
func printSiteInfo(dir string, m meta) {
	fmt.Println()
	output.Success("site %q ready", m.Slug)
	fmt.Printf("  Directory:   %s\n", dir)
	fmt.Printf("  Site:        https://%s.ddev.site\n", m.Slug)
	fmt.Printf("  WP Admin:    https://%s.ddev.site/wp-admin\n", m.Slug)
	fmt.Printf("  Login:       %s / %s\n", m.AdminUser, m.AdminPassword)
	fmt.Printf("  Email:       %s\n", m.AdminEmail)

	if out, err := ddev.Output(dir, "describe", "-j"); err == nil {
		var parsed struct {
			Raw struct {
				MailpitURL    string `json:"mailpit_url"`
				MailpitHTTPS  string `json:"mailpit_https_url"`
				PHPMyAdminURL string `json:"dbinfo,omitempty"`
			} `json:"raw"`
		}
		if json.Unmarshal([]byte(out), &parsed) == nil {
			if parsed.Raw.MailpitHTTPS != "" {
				fmt.Printf("  Mailpit:     %s\n", parsed.Raw.MailpitHTTPS)
			} else if parsed.Raw.MailpitURL != "" {
				fmt.Printf("  Mailpit:     %s\n", parsed.Raw.MailpitURL)
			}
		}
	}
	if m.PHPMyAdmin {
		fmt.Printf("  phpMyAdmin:  https://%s.ddev.site:8037\n", m.Slug)
	}
	if m.Redis {
		fmt.Printf("  Redis:       %s-redis:6379\n", m.Slug)
	}
	if m.Elasticsearch {
		fmt.Printf("  Elasticsearch: https://%s.ddev.site:9200\n", m.Slug)
	}
	if m.XDebug {
		fmt.Printf("  XDebug:      enabled (toggle with: wpdev site exec %s -- xdebug on|off)\n", m.Slug)
	} else {
		fmt.Printf("  XDebug:      disabled\n")
	}
	if m.MediaProxy != "" {
		fmt.Printf("  Media proxy: %s (missing uploads fall back here)\n", m.MediaProxy)
	}
}

func generatePassword(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[cryptoRandInt(len(charset))]
	}
	return string(b)
}

func cryptoRandInt(max int) int {
	n, err := crand.Int(crand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0
	}
	return int(n.Int64())
}

func list() error {
	root := sitesRoot()
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) == 0 {
		fmt.Println("No sites found. Create one with: wpdev site create <slug>")
		return nil
	}

	found := false
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		slug := e.Name()
		dir := filepath.Join(root, slug)
		if _, err := os.Stat(filepath.Join(dir, ".ddev")); err != nil {
			continue
		}
		found = true

		status := "unknown"
		if out, err := ddev.Output(dir, "describe", "-j"); err == nil {
			var parsed struct {
				Raw struct {
					Status string `json:"status"`
				} `json:"raw"`
			}
			if json.Unmarshal([]byte(out), &parsed) == nil {
				status = parsed.Raw.Status
			}
		}

		fmt.Printf("── %s (%s) ──\n", slug, status)
		if m, err := loadMeta(dir); err == nil {
			printSiteInfo(dir, *m)
		} else {
			fmt.Println("  (no saved credentials — site may have been created outside wpdev)")
		}
		fmt.Println()
	}
	if !found {
		fmt.Println("No sites found. Create one with: wpdev site create <slug>")
	}
	return nil
}

func startStop(args []string, action string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site %s <slug>", action)
	}
	slug := args[0]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	return ddev.Run(dir, action)
}

func del(args []string) error {
	var slug string
	force := false
	for _, a := range args {
		switch a {
		case "--force", "-f":
			force = true
		default:
			slug = a
		}
	}
	if slug == "" {
		return fmt.Errorf("usage: wpdev site delete <slug> [--force]")
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	if !force && !prompt.Confirm(fmt.Sprintf("This will permanently delete %q and its database. Continue?", slug)) {
		fmt.Println("aborted")
		return nil
	}
	if err := ddev.Run(dir, "delete", "-Oy"); err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	output.Success("site %q deleted", slug)
	return nil
}

func sshInto(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site ssh <slug>")
	}
	slug := args[0]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	return ddev.Run(dir, "ssh")
}

func execIn(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site exec <slug> -- <command...>")
	}
	slug := args[0]
	rest := args[1:]
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return fmt.Errorf("usage: wpdev site exec <slug> -- <command...>")
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	return ddev.Run(dir, append([]string{"exec", "--"}, rest...)...)
}

func wpCli(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site wp <slug> -- <wp-cli args...>")
	}
	slug := args[0]
	rest := args[1:]
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	return ddev.Run(dir, append([]string{"wp", "--"}, rest...)...)
}