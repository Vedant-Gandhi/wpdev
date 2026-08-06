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

// siteJSON is site list --json's per-site shape. Mirrors what
// printSiteInfo shows in text form, so the two stay in sync by
// construction rather than by remembering to update both.
type siteJSON struct {
	Slug          string `json:"slug"`
	Status        string `json:"status"`
	Directory     string `json:"directory"`
	URL           string `json:"url"`
	AdminURL      string `json:"admin_url"`
	AdminUser     string `json:"admin_user,omitempty"`
	AdminEmail    string `json:"admin_email,omitempty"`
	MailpitURL    string `json:"mailpit_url,omitempty"`
	PHPMyAdminURL string `json:"phpmyadmin_url,omitempty"`
	RedisAddr     string `json:"redis_addr,omitempty"`
	ElasticURL    string `json:"elasticsearch_url,omitempty"`
	XDebug        bool   `json:"xdebug"`
	MediaProxy    string `json:"media_proxy,omitempty"`
	LoginURL      string `json:"login_url,omitempty"`
	HasMeta       bool   `json:"has_meta"`
}

func list(args []string, env Environment) error {
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		}
	}

	root := sitesRoot()
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) == 0 {
		if asJSON {
			fmt.Println("[]")
			return nil
		}
		fmt.Println("No sites found. Create one with: wpdev site create <slug>")
		return nil
	}

	var records []siteJSON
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

		var describeRaw struct {
			Raw struct {
				Status       string `json:"status"`
				MailpitURL   string `json:"mailpit_url"`
				MailpitHTTPS string `json:"mailpit_https_url"`
			} `json:"raw"`
		}
		status := "unknown"
		if out, err := env.Describe(dir); err == nil {
			if json.Unmarshal([]byte(out), &describeRaw) == nil {
				status = describeRaw.Raw.Status
			}
		}

		if !asJSON {
			fmt.Printf("── %s (%s) ──\n", slug, status)
			if m, err := loadMeta(dir); err == nil {
				printSiteInfo(dir, *m, env)
			} else {
				fmt.Println("  (no saved credentials — site may have been created outside wpdev)")
			}
			fmt.Println()
			continue
		}

		rec := siteJSON{
			Slug:      slug,
			Status:    status,
			Directory: dir,
			URL:       fmt.Sprintf("https://%s.ddev.site", slug),
			AdminURL:  fmt.Sprintf("https://%s.ddev.site/wp-admin", slug),
		}
		if describeRaw.Raw.MailpitHTTPS != "" {
			rec.MailpitURL = describeRaw.Raw.MailpitHTTPS
		} else {
			rec.MailpitURL = describeRaw.Raw.MailpitURL
		}
		if m, err := loadMeta(dir); err == nil {
			rec.HasMeta = true
			rec.AdminUser = m.AdminUser
			rec.AdminEmail = m.AdminEmail
			rec.XDebug = m.XDebug
			rec.MediaProxy = m.MediaProxy
			if m.PHPMyAdmin {
				rec.PHPMyAdminURL = fmt.Sprintf("https://%s.ddev.site:8037", slug)
			}
			if m.Redis {
				rec.RedisAddr = fmt.Sprintf("%s-redis:6379", slug)
			}
			if m.Elasticsearch {
				rec.ElasticURL = fmt.Sprintf("https://%s.ddev.site:9200", slug)
			}
			if url, err := generateLoginURL(dir, m.AdminUser, env); err == nil {
				rec.LoginURL = url
			}
		}
		records = append(records, rec)
	}

	if asJSON {
		if records == nil {
			records = []siteJSON{}
		}
		data, err := json.MarshalIndent(records, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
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