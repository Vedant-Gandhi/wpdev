package site

import (
	"wpdev/internal/output"
	"wpdev/internal/validate"
)

func printRepairUsage() {
	output.Usage(
		"Usage: wpdev site repair <slug>",
		"",
		"Re-writes wpdev's generated mu-plugins for the site: the magic-login",
		"plugin always, and the media-proxy plugin if one is configured.",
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

func repair(args []string) error {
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
