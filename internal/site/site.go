package site

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"wpdev/internal/ddev"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
	"wpdev/internal/versions"
)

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
	var slug, php, wp, db, webserver string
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
	); err != nil {
		return err
	}
	if err := ddev.Run(dir, "start"); err != nil {
		return err
	}
	if err := ddev.Run(dir, "wp", "core", "download", "--version="+wp, "--force"); err != nil {
		return err
	}

	fmt.Printf("✓ Site %q created at %s\n", slug, dir)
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

func list() error {
	root := sitesRoot()
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) == 0 {
		fmt.Println("No sites found. Create one with: wpdev site create <slug>")
		return nil
	}

	found := false
	fmt.Printf("%-20s %-10s %-30s %-8s\n", "SLUG", "STATUS", "URL", "PHP")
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

		status, url, php := "unknown", "-", "-"
		if out, err := ddev.Output(dir, "describe", "-j"); err == nil {
			var parsed struct {
				Raw struct {
					Status     string `json:"status"`
					PrimaryURL string `json:"primary_url"`
					PHPVersion string `json:"php_version"`
				} `json:"raw"`
			}
			if json.Unmarshal([]byte(out), &parsed) == nil {
				status, url, php = parsed.Raw.Status, parsed.Raw.PrimaryURL, parsed.Raw.PHPVersion
			}
		}
		fmt.Printf("%-20s %-10s %-30s %-8s\n", slug, status, url, php)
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
