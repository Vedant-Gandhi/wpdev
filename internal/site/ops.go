package site

import (
	"encoding/json"
	"fmt"
	"os"

	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
)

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

	Multisite       string   `json:"multisite,omitempty"`
	NetworkAdminURL string   `json:"network_admin_url,omitempty"`
	Subsites        []string `json:"subsites,omitempty"`

	HasMeta bool `json:"has_meta"`
}

// listedSlugs is the one site asked for, or every site there is.
func listedSlugs(only string) ([]string, error) {
	if only != "" {
		if err := validate.Slug(only); err != nil {
			return nil, err
		}
		if _, err := requireProject(only); err != nil {
			return nil, err
		}
		return []string{only}, nil
	}
	entries, err := os.ReadDir(project.Root())
	if err != nil {
		return nil, nil
	}
	var slugs []string
	for _, e := range entries {
		if e.IsDir() && project.IsProject(siteDir(e.Name())) {
			slugs = append(slugs, e.Name())
		}
	}
	return slugs, nil
}

func list(args []string, env Environment) error {
	asJSON := false
	only := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--slug":
			var err error
			if only, i, err = nextArg(args, i); err != nil {
				return err
			}
		}
	}

	slugs, err := listedSlugs(only)
	if err != nil {
		return err
	}
	if len(slugs) == 0 {
		if asJSON {
			fmt.Println("[]")
			return nil
		}
		fmt.Println("No sites found. Create one with: wpdev site create <slug>")
		return nil
	}

	var records []siteJSON
	found := false
	for _, slug := range slugs {
		dir := siteDir(slug)
		found = true

		status := "unknown"
		ddevStatus, statusErr := env.Status(dir)
		if statusErr == nil {
			status = ddevStatus.Status
		}

		if !asJSON {
			fmt.Printf("── %s (%s) ──\n", slug, status)
			if m, err := loadMeta(dir); err == nil {
				printSiteInfoWithStatus(dir, *m, env, ddevStatus, statusErr)
			} else {
				fmt.Println("  (no saved credentials — site may have been created outside wpdev)")
			}
			fmt.Println()
			continue
		}

		rec := siteJSON{
			Slug:       slug,
			Status:     status,
			Directory:  dir,
			URL:        ddevStatus.PrimaryURL,
			MailpitURL: ddevStatus.MailpitURL,
			XDebug:     ddevStatus.XDebugEnabled,
		}
		if rec.URL != "" {
			rec.AdminURL = adminURL(rec.URL)
		}
		if svc, ok := ddevStatus.Services["phpmyadmin"]; ok {
			rec.PHPMyAdminURL = svc.Address()
		}
		if svc, ok := ddevStatus.Services["redis"]; ok {
			rec.RedisAddr = svc.Address()
		}
		if svc, ok := ddevStatus.Services["elasticsearch"]; ok {
			rec.ElasticURL = svc.Address()
		}
		if network, ok := project.ReadNetwork(dir); ok {
			rec.Multisite = network.Type
			if rec.URL != "" {
				rec.NetworkAdminURL = networkAdminURL(rec.URL)
			}
			if ddevStatus.Status == "running" {
				if sites, err := subsiteURLs(env, dir); err == nil {
					rec.Subsites = sites
				}
			}
		}
		if m, err := loadMeta(dir); err == nil {
			rec.HasMeta = true
			rec.AdminUser = m.AdminUser
			rec.AdminEmail = m.AdminEmail
			rec.MediaProxy = m.MediaProxy
			if ddevStatus.Status == "running" && rec.URL != "" {
				if url, err := generateLoginURL(rec.URL, dir, m.AdminUser, env); err == nil {
					rec.LoginURL = url
				}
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
	if action == "stop" {
		return env.Stop(dir)
	}
	shieldNetworkConfig(dir)
	if err := env.Start(dir); err != nil {
		return err
	}
	// ddev may have been given different ports since the last run.
	if err := alignNetwork(env, dir); err != nil {
		output.Warn("could not update the network's address, try 'wpdev site repair %s': %v", slug, err)
	}
	return nil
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
	what := "and its database"
	if _, ok := project.ReadNetwork(dir); ok {
		what = "with all its subsites and database"
	}
	if !force && !prompt.Confirm(fmt.Sprintf("This will permanently delete %q %s. Continue?", slug, what)) {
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
