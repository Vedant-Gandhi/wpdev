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
	Status(dir string) (ddev.SiteStatus, error)
	SupportedPHPVersions() ([]string, error)
}

// Versions is what this package needs from wherever version data comes from.
type Versions interface {
	PHP() ([]string, error)
	WordPress() ([]string, error)
	DB() []string
	Webserver() []string
}

// meta is what we persist per-site so `site list` can show credentials and service URLs again later without re-deriving anything.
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
func Run(args []string, env Environment, v Versions) error {
	if len(args) == 0 {
		printSiteUsage()
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "create":
		return create(rest, env, v)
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
	case "repair":
		return repair(rest)
	case "clone":
		return clone(rest, env)
	case "update":
		return update(rest, env, v)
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
		"  repair <slug>                       re-write wpdev's generated mu-plugins for the site",
		"  clone <slug> <new-slug>             duplicate a site's files, database, and settings",
		"  update <slug> [--php V] [--wp V]    change PHP/WordPress version on an existing site",
		"  snapshot create|list|restore|delete <slug> ...   local DB+uploads snapshots",
		"",
		"Run any subcommand with no arguments to see its specific usage.",
	)
}

// printSiteInfo prints the site URL, mailpit/phpMyAdmin URLs, and admin
// credentials right after creation, and is reused by `site list` per-site.
// printSiteInfo fetches status itself before printing — used by
// create(), which doesn't have one lying around already. Callers that
// already fetched a status (list()'s text path) should call
// printSiteInfoWithStatus directly instead, to avoid a second
// env.Status() round-trip for the same site.
func printSiteInfo(dir string, m meta, env Environment) {
	status, statusErr := env.Status(dir)
	printSiteInfoWithStatus(dir, m, env, status, statusErr)
}

func printSiteInfoWithStatus(dir string, m meta, env Environment, status ddev.SiteStatus, statusErr error) {
	fmt.Println()
	output.Success("site %q ready", m.Slug)
	fmt.Printf("  Directory:   %s\n", dir)
	fmt.Printf("  Site:        https://%s.ddev.site\n", m.Slug)
	fmt.Printf("  WP Admin:    https://%s.ddev.site/wp-admin\n", m.Slug)
	fmt.Printf("  Login:       %s / %s\n", m.AdminUser, m.AdminPassword)
	fmt.Printf("  Email:       %s\n", m.AdminEmail)

	if statusErr == nil && status.Status == "running" {
		if loginURL, err := generateLoginURL(m.Slug, dir, m.AdminUser, env); err == nil {
			fmt.Printf("  Login URL:   %s\n", loginURL)
		} else {
			output.Warn("could not generate login URL: %v", err)
		}
	}
	// Site isn't running (or status couldn't be determined) — skip the
	// login URL entirely rather than attempting a wp-cli call that
	// needs a live container. Not worth a warning: a stopped site not
	// having a fresh login link is expected, not an error.

	if statusErr == nil && status.MailpitURL != "" {
		fmt.Printf("  Mailpit:     %s\n", status.MailpitURL)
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