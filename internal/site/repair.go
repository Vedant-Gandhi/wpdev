package site

import (
	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/validate"
)

func printRepairUsage() {
	output.Usage(
		"Usage: wpdev site repair <slug>",
		"",
		"Re-writes wpdev's generated files for the site: the magic-login plugin,",
		"the media-proxy plugin if one is configured, and for a multisite its",
		"plugin, rewrite rules and address.",
		"",
		"These files are gitignored by design (see .gitignore in the site's",
		"directory) since they're local dev tooling, not site source — which",
		"means a fresh git clone/checkout of a version-controlled wp-content",
		"won't have them. Run this afterward to put them back.",
		"",
		"Example:",
		"  wpdev site repair myblog",
	)
}

func repair(args []string, env Environment) error {
	if len(args) < 1 {
		printRepairUsage()
		return nil
	}
	slug := args[0]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	if err := writeMagicLoginPlugin(dir); err != nil {
		output.Warn("could not restore magic-login plugin: %v", err)
	} else {
		output.Success("magic-login plugin restored for %q", slug)
	}

	if network, ok := project.ReadNetwork(dir); ok {
		repairNetwork(slug, dir, network, env)
	}

	m, err := loadMeta(dir)
	if err != nil {
		output.Warn("no saved metadata for %q — can't tell if a media proxy should be restored", slug)
		return nil
	}
	if m.MediaProxy == "" {
		return nil
	}
	if err := writeMediaProxyPlugin(dir, m.MediaProxy); err != nil {
		output.Warn("could not restore media-proxy plugin: %v", err)
		return nil
	}
	output.Success("media-proxy plugin restored for %q (%s)", slug, m.MediaProxy)
	return nil
}

func repairNetwork(slug, dir string, network project.Network, env Environment) {
	status, err := env.Status(dir)
	if err != nil {
		output.Warn("could not read status from ddev: %v", err)
		return
	}
	shieldNetworkConfig(dir)
	if err := writeNetworkFiles(dir, network.Type, status.Webserver); err != nil {
		output.Warn("could not restore the network files: %v", err)
		return
	}
	output.Success("multisite plugin and rewrite rules restored for %q", slug)
	if status.Status != "running" {
		output.Warn("start %q to check the network's address", slug)
		return
	}
	if err := alignNetwork(env, dir); err != nil {
		output.Warn("could not update the network's address: %v", err)
		return
	}
	if err := env.Restart(dir); err != nil {
		output.Warn("restart failed: %v", err)
	}
}
