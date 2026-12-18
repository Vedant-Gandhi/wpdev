package site

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/validate"
)

func printCloneUsage() {
	output.Usage(
		"Usage: wpdev site clone <slug> <new-slug>",
		"",
		"Duplicates an existing site's files, database, and wpdev settings",
		"(PHP/WP/DB/webserver version, XDebug, phpMyAdmin, Redis, Elasticsearch,",
		"media proxy) under a new slug. The source site must be running, and its",
		"admin credentials are copied over as they are.",
		"",
		"Example:",
		"  wpdev site clone myblog myblog-staging",
	)
}

func clone(args []string, env Environment) (err error) {
	if len(args) < 2 {
		printCloneUsage()
		return nil
	}
	srcSlug, newSlug := args[0], args[1]
	if err := validate.Slug(srcSlug); err != nil {
		return err
	}
	if err := validate.Slug(newSlug); err != nil {
		return err
	}
	if srcSlug == newSlug {
		return fmt.Errorf("source and new slug must be different")
	}

	srcDir, err := requireProject(srcSlug)
	if err != nil {
		return err
	}
	srcMeta, err := loadMeta(srcDir)
	if err != nil {
		return fmt.Errorf("no saved metadata for %q — was it created by wpdev? can't clone its config safely", srcSlug)
	}

	if err := env.Ready(); err != nil {
		return err
	}
	if err := requireFreeSlug(newSlug, env); err != nil {
		return err
	}
	newDir := siteDir(newSlug)

	fmt.Printf("Reading %q's current config...\n", srcSlug)
	src, err := env.Status(srcDir)
	if err != nil {
		return err
	}
	if src.Status != "running" {
		return fmt.Errorf("%q is not running — start it with: wpdev site start %s", srcSlug, srcSlug)
	}
	if src.PHPVersion == "" || src.Webserver == "" || src.Database == "" || src.PrimaryURL == "" {
		return fmt.Errorf("could not determine %q's current config from ddev", srcSlug)
	}

	network, isNetwork := project.ReadNetwork(srcDir)
	var hostnames []string
	if isNetwork && network.Type == project.Subdomain {
		hostnames = []string{"*." + newSlug}
	}

	fmt.Printf("Exporting %q's database...\n", srcSlug)
	dbDump, err := os.CreateTemp("", "wpdev-clone-*.sql.gz")
	if err != nil {
		return err
	}
	dbDump.Close()
	defer os.Remove(dbDump.Name())
	if err := env.ExportDB(srcDir, dbDump.Name()); err != nil {
		return err
	}

	fmt.Printf("Copying files to %s...\n", newDir)
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		return err
	}
	installed := false
	defer func() {
		if err != nil && !installed {
			discardPartialSite(newDir, env)
		}
	}()
	if err := copyDir(srcDir, newDir); err != nil {
		return fmt.Errorf("failed to copy site files: %w", err)
	}
	// The clone gets its own ddev config below, so the copied one has to go.
	if err := os.RemoveAll(filepath.Join(newDir, ".ddev")); err != nil {
		return fmt.Errorf("could not remove copied .ddev config: %w", err)
	}

	fmt.Printf("Configuring %q...\n", newSlug)
	if err := env.Configure(newDir, ddev.ConfigureOptions{
		ProjectName:   newSlug,
		PHPVersion:    src.PHPVersion,
		WebserverType: src.Webserver,
		Database:      src.Database,
		XDebugEnabled: src.XDebugEnabled,

		AdditionalHostnames: hostnames,
	}); err != nil {
		return err
	}
	if isNetwork {
		if err := writeNetworkFiles(newDir, network.Type, src.Webserver); err != nil {
			return err
		}
	}
	if err := env.Start(newDir); err != nil {
		return err
	}

	fmt.Println("Importing database...")
	if err := env.ImportDB(newDir, dbDump.Name()); err != nil {
		return err
	}
	installed = true // the site works now, so keep it even if something below fails on failures are warnings, the site works

	dst, err := env.Status(newDir)
	if err != nil {
		return err
	}
	fmt.Println("Updating site URLs in the database...")
	if isNetwork {
		if err := alignNetwork(env, newDir); err != nil {
			output.Warn("could not move the network, try 'wpdev site repair %s': %v", newSlug, err)
		}
	} else {
		for _, r := range urlReplacements(src.PrimaryURL, dst.PrimaryURL) {
			if err := env.WP(newDir, searchReplaceArgs(r[0], r[1])); err != nil {
				output.Warn("search-replace failed, site URLs may still point at %q: %v", srcSlug, err)
				break
			}
		}
	}

	newMeta := *srcMeta
	newMeta.Slug = newSlug
	newMeta.CreatedAt = time.Now()
	added := false
	for _, a := range project.Addons {
		_, wanted := src.Services[a.Service]
		if wanted {
			fmt.Printf("Adding %s...\n", a.Service)
			if err := env.AddOn(newDir, a.Name); err != nil {
				output.Warn("could not add %s: %v", a.Service, err)
				wanted = false
			}
		}
		newMeta.SetService(a.Service, wanted)
		added = added || wanted
	}
	if added {
		if err := env.Restart(newDir); err != nil {
			output.Warn("restart after adding add-ons failed: %v", err)
		}
	}

	if err := saveMeta(newDir, newMeta); err != nil {
		output.Warn("could not save site metadata: %v", err)
	}

	printSiteInfo(newDir, newMeta, env)
	return nil
}

// The pairs run from the most specific to the broadest, so each one only catches what's left.
func urlReplacements(oldURL, newURL string) [][2]string {
	o, errOld := url.Parse(oldURL)
	n, errNew := url.Parse(newURL)
	if errOld != nil || errNew != nil || o.Hostname() == "" || n.Hostname() == "" {
		return nil
	}
	pairs := [][2]string{{oldURL, newURL}}
	// Older sites saved their links without a port.
	if o.Port() != "" {
		pairs = append(pairs, [2]string{o.Scheme + "://" + o.Hostname(), newURL})
	}
	return append(pairs, [2]string{"//" + o.Hostname(), "//" + n.Hostname()})
}

func copyDir(src, dst string) error {
	cmd := exec.Command("cp", "-a", src+"/.", dst)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
