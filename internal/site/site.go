// Package site implements `wpdev site <subcommand>` — creating, listing,
// and managing individual WordPress/DDEV projects.

package site

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
)

// Environment is what this package needs from whatever dev-tooling backend
// is actually running the project. Declared here, by the caller, per Go
// convention — not by the package that implements it (internal/engine/ddev). Only
// ddev is implemented today; a second implementation just needs to satisfy
// this same shape, no changes required here.
type Environment interface {
	Configure(dir string, opts ddev.ConfigureOptions) error
	Start(dir string) error
	Stop(dir string) error
	Delete(dir string) error
	Restart(dir string) error
	SSH(dir string) error
	Exec(dir string, args []string) error
	WP(dir string, args []string) error
	WPOutput(dir string, args []string) (string, error)
	ImportDB(dir, src string) error
	ExportDB(dir, dest string) error
	AddOn(dir, name string) error
	RemoveAddOn(dir, name string) error
	Describe(dir string) (string, error)
	// SupportedPHPVersions reports which PHP versions this engine can
	// actually build — separate from versions.PHP(), which reports
	// which PHP versions exist upstream. Callers building a picker
	// should intersect the two.
	SupportedPHPVersions() ([]string, error)
}

// meta is what we persist per-site so `site list` can show credentials
// and service URLs again later without re-deriving anything.
//
// Deliberately does NOT include PHP/WP/DB/webserver version — those are
// either facts ddev already tracks (PHP/DB/webserver, readable live via
// Describe) or facts nothing but wp-cli can know accurately (WordPress
// version, since it can change via `wp core update` outside wpdev
// entirely). Caching either would go stale silently; querying live never
// does.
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

// Run dispatches `wpdev site <subcommand>`. env is supplied by the
// caller (main), which owns constructing the concrete implementation —
// this package only ever touches it through the Environment interface.
func Run(args []string, env Environment) error {
	if len(args) == 0 {
		printSiteUsage()
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "create":
		return create(rest, env)
	case "list":
		return list(rest, env)
	case "start":
		return startStop(rest, "start", env)
	case "stop":
		return startStop(rest, "stop", env)
	case "delete":
		return del(rest, env)
	case "ssh":
		return sshInto(rest, env)
	case "exec":
		return execIn(rest, env)
	case "wp":
		return wpCli(rest, env)
	case "login":
		return login(rest, env)
	case "db":
		return dbCmd(rest, env)
	case "media-proxy":
		return mediaProxyCmd(rest)
	case "clone":
		return clone(rest, env)
	case "update":
		return update(rest, env)
	case "snapshot":
		return snapshotCmd(rest, env)
	default:
		printSiteUsage()
		fmt.Printf("\nUnrecognized subcommand: %s\n", sub)
		return nil
	}
}

func printSiteUsage() {
	output.Usage(
		"Usage: wpdev site <subcommand> ...",
		"",
		"Subcommands:",
		"  create <slug> [flags]              create a new WordPress site",
		"  list [--json]                       list all sites",
		"  start <slug>                        start a stopped site",
		"  stop <slug>                         stop a running site",
		"  delete <slug> [--force]             delete a site and its database",
		"  ssh <slug>                          shell into the site's container",
		"  exec <slug> -- <command...>         run one command in the container",
		"  wp <slug> -- <wp-cli args...>       run wp-cli against the site",
		"  login <slug> [--user <name>]        generate a one-time login link",
		"  db import|export <slug> ...         import or export the database",
		"  media-proxy set|show|remove <slug>  manage the missing-uploads proxy",
		"  clone <slug> <new-slug>             duplicate a site's files, database, and settings",
		"  update <slug> [--php V] [--wp V]    change PHP/WordPress version on an existing site",
		"  snapshot create|list|restore|delete <slug> ...   local DB+uploads snapshots",
		"",
		"Run any subcommand with no arguments to see its specific usage.",
	)
}

// printSiteInfo prints the site URL, mailpit/phpMyAdmin URLs, and admin
// credentials right after creation, and is reused by `site list` per-site.
func printSiteInfo(dir string, m meta, env Environment) {
	fmt.Println()
	output.Success("site %q ready", m.Slug)
	fmt.Printf("  Directory:   %s\n", dir)
	fmt.Printf("  Site:        https://%s.ddev.site\n", m.Slug)
	fmt.Printf("  WP Admin:    https://%s.ddev.site/wp-admin\n", m.Slug)
	fmt.Printf("  Login:       %s / %s\n", m.AdminUser, m.AdminPassword)
	fmt.Printf("  Email:       %s\n", m.AdminEmail)
	if loginURL, err := generateLoginURL(dir, m.AdminUser, env); err == nil {
		fmt.Printf("  Login URL:   %s\n", loginURL)
	} else {
		output.Warn("could not generate login URL: %v", err)
	}

	if out, err := env.Describe(dir); err == nil {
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