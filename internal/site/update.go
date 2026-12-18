package site

import (
	"fmt"
	"strings"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
	"wpdev/internal/validate"
)

func printUpdateUsage() {
	output.Usage(
		"Usage: wpdev site update <slug> [--php <version>] [--wp <version>]",
		"",
		"Changes PHP and/or WordPress version on an existing site in place —",
		"no need to delete and recreate it. At least one of --php/--wp is required.",
		"Reads the site's current PHP/DB/webserver config live from ddev, so it",
		"always reflects reality even if something changed it outside wpdev.",
		"",
		"Example:",
		"  wpdev site update myblog --php 8.4",
		"  wpdev site update myblog --wp 6.7",
	)
}

func update(args []string, env Environment, v Versions) error {
	var slug, php, wp string
	i := 0
	for i < len(args) {
		var err error
		switch args[i] {
		case "--php":
			php, i, err = nextArg(args, i)
		case "--wp":
			wp, i, err = nextArg(args, i)
		default:
			if !strings.HasPrefix(args[i], "-") {
				slug = args[i]
			} else {
				printUpdateUsage()
				fmt.Printf("\nUnrecognized flag: %s\n", args[i])
				return nil
			}
		}
		if err != nil {
			return err
		}
		i++
	}

	if slug == "" || (php == "" && wp == "") {
		printUpdateUsage()
		return nil
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	if php != "" {
		phpOpts, err := v.BuildablePHP(env)
		if err != nil {
			return err
		}
		if err := validate.InList(php, phpOpts); err != nil {
			return err
		}
	}
	if wp != "" {
		wpOpts, err := v.WordPress()
		if err != nil {
			return err
		}
		if err := validate.InList(wp, wpOpts); err != nil {
			return err
		}
	}

	if php != "" {
		cfg, err := env.Status(dir)
		if err != nil {
			return err
		}
		if cfg.Webserver == "" || cfg.Database == "" {
			return fmt.Errorf("could not determine %q's current database/webserver config from ddev — is it running?", slug)
		}
		if php == cfg.PHPVersion {
			fmt.Printf("Already on PHP %s, nothing to do.\n", php)
		} else {
			fmt.Printf("Updating PHP %s -> %s...\n", cfg.PHPVersion, php)
			// db/webserver/xdebug passed through unchanged — Configure
			// takes the full set every time, so this only actually
			// changes what we explicitly override here.
			if err := env.Configure(dir, ddev.ConfigureOptions{
				ProjectName:   slug,
				PHPVersion:    php,
				WebserverType: cfg.Webserver,
				Database:      cfg.Database,
				XDebugEnabled: cfg.XDebugEnabled,
			}); err != nil {
				return err
			}
			if err := env.Restart(dir); err != nil {
				return err
			}
		}
	}

	if wp != "" {
		fmt.Printf("Updating WordPress to %s...\n", wp)
		// No "is it already this version" check needed here — wp-cli's
		// own `core update` is a safe no-op if it already is.
		if err := env.WP(dir, []string{"core", "update", "--version=" + wp, "--force"}); err != nil {
			return err
		}
		// New code may need a newer database schema than the one in place.
		if err := env.WP(dir, []string{"core", "update-db"}); err != nil {
			return err
		}
	}

	output.Success("%q updated", slug)
	return nil
}
