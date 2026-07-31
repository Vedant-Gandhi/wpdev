package site

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"wpdev/internal/ddev"
	"wpdev/internal/output"
)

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
		fmt.Printf("  Media proxy: %s (missing uploads redirect here)\n", m.MediaProxy)
	}
}