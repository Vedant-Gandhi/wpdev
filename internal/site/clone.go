package site

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
	"wpdev/internal/validate"
)

func printCloneUsage() {
	output.Usage(
		"Usage: wpdev site clone <slug> <new-slug>",
		"",
		"Duplicates an existing site's files, database, and wpdev settings",
		"(PHP/WP/DB/webserver version, XDebug, phpMyAdmin, Redis, Elasticsearch,",
		"media proxy) under a new slug. A fresh set of admin credentials from",
		"the source site is copied over as-is.",
		"",
		"Example:",
		"  wpdev site clone myblog myblog-staging",
	)
}

func clone(args []string, env Environment) error {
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

	newDir := siteDir(newSlug)
	if _, err := os.Stat(newDir); err == nil {
		return fmt.Errorf("a site directory already exists at %s", newDir)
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
	if err := copyDir(srcDir, newDir); err != nil {
		return fmt.Errorf("failed to copy site files: %w", err)
	}
	// The source's own ddev config (project name, container state) doesn't
	// apply to the clone — it gets a fresh one below via env.Configure.
	if err := os.RemoveAll(filepath.Join(newDir, ".ddev")); err != nil {
		output.Warn("could not remove copied .ddev config: %v", err)
	}

	fmt.Printf("Reading %q's current config...\n", srcSlug)
	srcCfg, err := currentDdevConfig(srcDir, env)
	if err != nil {
		return err
	}

	fmt.Printf("Configuring %q...\n", newSlug)
	if err := env.Configure(newDir, ddev.ConfigureOptions{
		ProjectName:   newSlug,
		PHPVersion:    srcCfg.PHP,
		WebserverType: srcCfg.Webserver,
		Database:      srcCfg.Database,
		XDebugEnabled: srcCfg.XDebug,
	}); err != nil {
		return err
	}
	if err := env.Start(newDir); err != nil {
		return err
	}

	fmt.Println("Importing database...")
	if err := env.ImportDB(newDir, dbDump.Name()); err != nil {
		return err
	}

	fmt.Println("Updating site URLs in the database...")
	oldURL := "https://" + srcSlug + ".ddev.site"
	newURL := "https://" + newSlug + ".ddev.site"
	if err := env.WP(newDir, []string{"search-replace", "--all-tables", "--precise", "--", oldURL, newURL}); err != nil {
		output.Warn("search-replace failed, site URLs may still point at %q: %v", srcSlug, err)
	}

	if srcMeta.PHPMyAdmin {
		fmt.Println("Adding phpMyAdmin...")
		if err := env.AddOn(newDir, "ddev/ddev-phpmyadmin"); err != nil {
			output.Warn("could not add phpMyAdmin: %v", err)
			srcMeta.PHPMyAdmin = false
		}
	}
	if srcMeta.Redis {
		fmt.Println("Adding Redis...")
		if err := env.AddOn(newDir, "ddev/ddev-redis"); err != nil {
			output.Warn("could not add Redis: %v", err)
			srcMeta.Redis = false
		}
	}
	if srcMeta.Elasticsearch {
		fmt.Println("Adding Elasticsearch...")
		if err := env.AddOn(newDir, "ddev/ddev-elasticsearch"); err != nil {
			output.Warn("could not add Elasticsearch: %v", err)
			srcMeta.Elasticsearch = false
		}
	}
	if srcMeta.PHPMyAdmin || srcMeta.Redis || srcMeta.Elasticsearch {
		if err := env.Restart(newDir); err != nil {
			output.Warn("restart after adding add-ons failed: %v", err)
		}
	}

	newMeta := *srcMeta
	newMeta.Slug = newSlug
	newMeta.CreatedAt = time.Now()
	if err := saveMeta(newDir, newMeta); err != nil {
		output.Warn("could not save site metadata: %v", err)
	}

	printSiteInfo(newDir, newMeta, env)
	return nil
}

// copyDir copies the contents of src into dst (which must already exist)
// via `cp -a`, preserving permissions and symlinks. wpdev already assumes
// standard host tools like tar/curl are available elsewhere (install.sh
// requires them too), so shelling out here rather than hand-rolling a
// recursive copy in Go keeps this consistent with the rest of the codebase.
func copyDir(src, dst string) error {
	cmd := exec.Command("cp", "-a", src+"/.", dst)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}