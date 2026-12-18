package site

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
)

func printConvertUsage() {
	output.Usage(
		"Usage: wpdev site convert <slug> [--type <subdomain|subdirectory>] [-y]",
		"",
		"Turns a single site into a multisite network. The site must be running.",
		"A snapshot is taken first, so the conversion can be rolled back.",
		"",
		"Flags:",
		"  --type <subdomain|subdirectory>   kind of network, default: subdomain",
		"  -y, --yes                         skip the confirmation",
		"",
		"Example:",
		"  wpdev site convert myblog --type subdirectory",
	)
}

func convert(args []string, env Environment) error {
	var slug, netType string
	yes := false
	for i := 0; i < len(args); i++ {
		var err error
		switch args[i] {
		case "--type":
			if netType, i, err = nextArg(args, i); err != nil {
				return err
			}
		case "-y", "--yes":
			yes = true
		default:
			if strings.HasPrefix(args[i], "-") {
				printConvertUsage()
				fmt.Printf("\nUnrecognized flag: %s\n", args[i])
				return nil
			}
			slug = args[i]
		}
	}
	if slug == "" {
		printConvertUsage()
		return nil
	}
	if netType == "" {
		netType = project.Subdomain
	}
	if err := validate.InList(netType, project.NetworkTypes); err != nil {
		return err
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	if network, ok := project.ReadNetwork(dir); ok {
		return fmt.Errorf("%q is already a %s network", slug, network.Type)
	}
	if err := env.Ready(); err != nil {
		return err
	}
	status, err := env.Status(dir)
	if err != nil {
		return err
	}
	if status.Status != "running" {
		return fmt.Errorf("%q is not running — start it with: wpdev site start %s", slug, slug)
	}
	if status.Webserver == "" || status.Database == "" || status.PHPVersion == "" {
		return fmt.Errorf("could not determine %q's current config from ddev", slug)
	}

	if !yes && !prompt.Confirm(fmt.Sprintf("This turns %q into a %s network, and a network can't be turned back into a single site. Continue?", slug, netType)) {
		fmt.Println("aborted")
		return nil
	}

	backup := "before-multisite-" + time.Now().Format("20060102-150405")
	if err := snapshotCreate([]string{slug, backup}, env); err != nil {
		return fmt.Errorf("could not take a snapshot first, nothing was changed: %w", err)
	}

	fmt.Printf("Converting %q to a %s network...\n", slug, netType)
	convertArgs := []string{"core", "multisite-convert"}
	if netType == project.Subdomain {
		convertArgs = append(convertArgs, "--subdomains")
	}
	if err := env.WP(dir, convertArgs); err != nil {
		return fmt.Errorf("%w — roll back with: wpdev site snapshot restore %s %s", err, slug, backup)
	}
	if err := protectNetworkConfig(env, dir); err != nil {
		return err
	}
	if err := writeNetworkFiles(dir, netType, status.Webserver); err != nil {
		return err
	}

	// Subdomains need ddev to answer for the wildcard, on top of any names it already has.
	if netType == project.Subdomain {
		wildcard := "*." + slug
		if !slices.Contains(status.AdditionalHostnames, wildcard) {
			if err := env.Configure(dir, ddev.ConfigureOptions{
				ProjectName:         slug,
				PHPVersion:          status.PHPVersion,
				WebserverType:       status.Webserver,
				Database:            status.Database,
				XDebugEnabled:       status.XDebugEnabled,
				AdditionalHostnames: append(slices.Clone(status.AdditionalHostnames), wildcard),
			}); err != nil {
				return err
			}
		}
	}
	if err := env.Restart(dir); err != nil {
		return err
	}
	if err := alignNetwork(env, dir); err != nil {
		output.Warn("could not update the network's address, try 'wpdev site repair %s': %v", slug, err)
	}

	meta, err := loadMeta(dir)
	if err != nil {
		output.Success("%q is now a %s network", slug, netType)
		return nil
	}
	printSiteInfo(dir, *meta, env)
	return nil
}

// shieldNetworkConfig keeps ddev from overwriting a network's wp-config.php
// on the restart that is about to happen.
func shieldNetworkConfig(dir string) {
	changed, err := project.KeepNetworkConfig(dir)
	switch {
	case err != nil:
		output.Warn("could not protect wp-config.php from ddev: %v", err)
	case changed:
		output.Success("kept ddev from overwriting the network settings in wp-config.php")
	}
}
