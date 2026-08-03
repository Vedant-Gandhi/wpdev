package site

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"wpdev/internal/output"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
)

func list(env Environment) error {
	root := sitesRoot()
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) == 0 {
		fmt.Println("No sites found. Create one with: wpdev site create <slug>")
		return nil
	}

	found := false
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		slug := e.Name()
		dir := filepath.Join(root, slug)
		if _, err := os.Stat(filepath.Join(dir, ".ddev")); err != nil {
			continue
		}
		found = true

		status := "unknown"
		if out, err := env.Describe(dir); err == nil {
			var parsed struct {
				Raw struct {
					Status string `json:"status"`
				} `json:"raw"`
			}
			if json.Unmarshal([]byte(out), &parsed) == nil {
				status = parsed.Raw.Status
			}
		}

		fmt.Printf("── %s (%s) ──\n", slug, status)
		if m, err := loadMeta(dir); err == nil {
			printSiteInfo(dir, *m, env)
		} else {
			fmt.Println("  (no saved credentials — site may have been created outside wpdev)")
		}
		fmt.Println()
	}
	if !found {
		fmt.Println("No sites found. Create one with: wpdev site create <slug>")
	}
	return nil
}

func startStop(args []string, action string, env Environment) error {
	if len(args) < 1 {
		output.Usage(fmt.Sprintf("Usage: wpdev site %s <slug>", action))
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
	if action == "start" {
		return env.Start(dir)
	}
	return env.Stop(dir)
}

func del(args []string, env Environment) error {
	var slug string
	force := false
	for _, a := range args {
		switch a {
		case "--force", "-f":
			force = true
		default:
			slug = a
		}
	}
	if slug == "" {
		output.Usage(
			"Usage: wpdev site delete <slug> [--force]",
			"",
			"Flags:",
			"  --force, -f   skip the confirmation prompt",
		)
		return nil
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	if !force && !prompt.Confirm(fmt.Sprintf("This will permanently delete %q and its database. Continue?", slug)) {
		fmt.Println("aborted")
		return nil
	}
	if err := env.Delete(dir); err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	output.Success("site %q deleted", slug)
	return nil
}

func sshInto(args []string, env Environment) error {
	if len(args) < 1 {
		output.Usage("Usage: wpdev site ssh <slug>")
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
	return env.SSH(dir)
}

func printExecUsage() {
	output.Usage(
		"Usage: wpdev site exec <slug> -- <command...>",
		"",
		"Example:",
		"  wpdev site exec myblog -- ls -la",
	)
}

func execIn(args []string, env Environment) error {
	if len(args) < 1 {
		printExecUsage()
		return nil
	}
	slug := args[0]
	rest := args[1:]
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		printExecUsage()
		return nil
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	return env.Exec(dir, rest)
}

func wpCli(args []string, env Environment) error {
	if len(args) < 1 {
		output.Usage(
			"Usage: wpdev site wp <slug> -- <wp-cli args...>",
			"",
			"Example:",
			"  wpdev site wp myblog -- plugin list",
		)
		return nil
	}
	slug := args[0]
	rest := args[1:]
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	return env.WP(dir, rest)
}