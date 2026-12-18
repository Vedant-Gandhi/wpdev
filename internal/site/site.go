// Package site implements `wpdev site <subcommand>` — creating, listing,
// and managing individual WordPress/DDEV projects.
package site

import (
	"fmt"
	"net/url"
	"strings"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/versions"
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
	ProjectDir(name string) (string, bool, error)
	Ready() error
}

// Versions is what this package needs from wherever version data comes from.
type Versions interface {
	BuildablePHP(env versions.Environment) ([]string, error)
	PHPChoices(buildable []string) []string
	WordPress() ([]string, error)
	DB() []string
	Webserver() []string
}

// meta is what we persist per-site so `site list` can show credentials again later.
type meta = project.Meta

var (
	saveMeta       = project.SaveMeta
	loadMeta       = project.LoadMeta
	siteDir        = project.Dir
	requireProject = project.Require
)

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

	// Addresses come from ddev, since its ports depend on what else is
	// running on this machine.
	url := ""
	if statusErr == nil {
		url = status.PrimaryURL
	}
	if url == "" {
		fmt.Printf("  Site:        unknown, could not read it from ddev\n")
	} else {
		fmt.Printf("  Site:        %s\n", url)
		fmt.Printf("  WP Admin:    %s\n", adminURL(url))
	}
	fmt.Printf("  Login:       %s / %s\n", m.AdminUser, m.AdminPassword)
	fmt.Printf("  Email:       %s\n", m.AdminEmail)

	// A stopped site has no login link; that's expected, not worth a warning.
	if url != "" && status.Status == "running" {
		if loginURL, err := generateLoginURL(url, dir, m.AdminUser, env); err == nil {
			fmt.Printf("  Login URL:   %s\n", loginURL)
		} else {
			output.Warn("could not generate login URL: %v", err)
		}
	}

	if statusErr == nil {
		if status.MailpitURL != "" {
			fmt.Printf("  Mailpit:     %s\n", status.MailpitURL)
		}
		for _, line := range []struct{ service, label string }{
			{"phpmyadmin", "phpMyAdmin:"},
			{"redis", "Redis:"},
			{"elasticsearch", "Elasticsearch:"},
		} {
			if svc, ok := status.Services[line.service]; ok {
				fmt.Printf("  %-12s %s\n", line.label, svc.Address())
			}
		}
		if status.XDebugEnabled {
			fmt.Printf("  XDebug:      enabled (toggle with: wpdev site exec %s -- xdebug on|off)\n", m.Slug)
		} else {
			fmt.Printf("  XDebug:      disabled\n")
		}
	}
	if m.MediaProxy != "" {
		fmt.Printf("  Media proxy: %s (missing uploads redirect here)\n", m.MediaProxy)
	}
	if hasExplicitPort(url) {
		fmt.Println("  Note:        another program holds the default web ports, so ddev is using the one above")
	}
}

func adminURL(siteURL string) string {
	return strings.TrimRight(siteURL, "/") + "/wp-admin"
}

// hasExplicitPort reports whether ddev had to use a non-default port.
func hasExplicitPort(siteURL string) bool {
	u, err := url.Parse(siteURL)
	return err == nil && u.Port() != ""
}
