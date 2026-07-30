package site

import (
	crand "crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"wpdev/internal/ddev"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
	"wpdev/internal/versions"
)

// meta is what we persist per-site so `site list` can show credentials
// and service URLs again later without re-deriving anything.
type meta struct {
	Slug          string    `json:"slug"`
	Title         string    `json:"title"`
	AdminUser     string    `json:"admin_user"`
	AdminPassword string    `json:"admin_password"`
	AdminEmail    string    `json:"admin_email"`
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
		fmt.Println("usage: wpdev site <create|list|start|stop|delete|ssh|exec|wp> ...")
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
	default:
		return fmt.Errorf("unknown site subcommand %q", sub)
	}
}

func create(args []string) error {
	var slug, php, wp, db, webserver, editor, title, adminUser, adminEmail, adminPass string
	var yes bool

	i := 0
	for i < len(args) {
		switch args[i] {
		case "--php":
			i++; php = args[i]
		case "--wp":
			i++; wp = args[i]
		case "--db":
			i++; db = args[i]
		case "--webserver":
			i++; webserver = args[i]
		case "--editor":
			i++; editor = args[i]
		case "--title":
			i++; title = args[i]
		case "--admin-user":
			i++; adminUser = args[i]
		case "--admin-email":
			i++; adminEmail = args[i]
		case "--admin-password":
			i++; adminPass = args[i]
		case "-y", "--yes":
			yes = true
		default:
			if !strings.HasPrefix(args[i], "-") {
				slug = args[i]
			} else {
				return fmt.Errorf("unknown flag %q", args[i])
			}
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

	php, err = resolve(php, "PHP version", phpOpts, yes, phpOpts[len(phpOpts)-1])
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
		"--xdebug-enabled=true",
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

	// phpMyAdmin isn't bundled by default anymore — add it as a ddev add-on.
	fmt.Println("Adding phpMyAdmin...")
	if err := ddev.Run(dir, "add-on", "get", "ddev/ddev-phpmyadmin"); err != nil {
		fmt.Printf("⚠ could not add phpMyAdmin: %v\n", err)
	} else if err := ddev.Run(dir, "restart"); err != nil {
		fmt.Printf("⚠ restart after adding phpMyAdmin failed: %v\n", err)
	}

	m := meta{
		Slug:          slug,
		Title:         title,
		AdminUser:     adminUser,
		AdminPassword: adminPass,
		AdminEmail:    adminEmail,
		CreatedAt:     time.Now(),
	}
	if err := saveMeta(dir, m); err != nil {
		fmt.Printf("⚠ could not save site metadata: %v\n", err)
	}

	printSiteInfo(dir, m)

	if err := openEditor(dir, editor, yes); err != nil {
		fmt.Printf("⚠ could not open editor: %v\n", err)
	}

	return nil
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
	fmt.Printf("\n✓ Site %q ready\n", m.Slug)
	fmt.Printf("  Site:        https://%s.ddev.site\n", m.Slug)
	fmt.Printf("  Admin:       https://%s.ddev.site/wp-admin  (%s / %s)\n", m.Slug, m.AdminUser, m.AdminPassword)
	fmt.Printf("  Email:       %s\n", m.AdminEmail)

	if out, err := ddev.Output(dir, "describe", "-j"); err == nil {
		var parsed struct {
			Raw struct {
				MailpitURL     string `json:"mailpit_url"`
				MailpitHTTPS   string `json:"mailpit_https_url"`
				PHPMyAdminURL  string `json:"dbinfo,omitempty"`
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
	// phpMyAdmin URL follows a predictable ddev convention once the add-on is installed.
	fmt.Printf("  phpMyAdmin:  https://%s.ddev.site:8037\n", m.Slug)
	fmt.Printf("  XDebug:      enabled (toggle with: wpdev site exec %s -- xdebug on|off)\n", m.Slug)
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

var validEditors = []string{"code", "cursor", "webstorm", "phpstorm", "subl", "vim", "none"}

func openEditor(dir, editor string, yes bool) error {
	if editor == "" {
		if yes {
			return nil
		}
		var err error
		editor, err = prompt.SelectOne("Open in editor?", validEditors)
		if err != nil {
			return err
		}
	}
	if editor == "none" {
		return nil
	}
	if err := validate.InList(editor, validEditors); err != nil {
		return err
	}
	bin, err := exec.LookPath(editor)
	if err != nil {
		return fmt.Errorf("%q not found on PATH — is it installed?", editor)
	}
	cmd := exec.Command(bin, dir)
	return cmd.Start()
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
	fmt.Printf("✓ Site %q deleted\n", slug)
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