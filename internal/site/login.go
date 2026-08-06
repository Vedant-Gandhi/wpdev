package site

import (
	"fmt"
	"strings"

	"wpdev/internal/output"
	"wpdev/internal/validate"
)

func printLoginUsage() {
	output.Usage(
		"Usage: wpdev site login <slug> [--user <username>]",
		"",
		"Generates a one-time, passwordless login link for the site.",
		"",
		"Flags:",
		"  --user <username>   which WP user to log in as (default: the site's saved admin user)",
		"",
		"Example:",
		"  wpdev site login myblog --user editor",
	)
}

// generateLoginURL creates a one-time, passwordless login link for user
// on the site at dir, using the wp-cli/login-command package — the same
// trick VIP CLI's login shortcut relies on. The package is installed on
// first use per-project (a no-op, not an error, if already installed).
func generateLoginURL(dir, user string, env Environment) (string, error) {
	_ = env.WP(dir, []string{"package", "install", "wp-cli/login-command"})

	// "--" stops wp-cli from parsing `user` as a flag if it happens to
	// start with a dash.
	url, err := env.WPOutput(dir, []string{"login", "create", "--url-only", "--", user})
	if err != nil {
		return "", fmt.Errorf("could not generate login link (is wp-cli/login-command installed, and is the site running?): %w", err)
	}
	return strings.TrimSpace(url), nil
}

// login generates a one-time magic login URL (no password needed) using
// the wp-cli/login-command package — the same trick VIP CLI's login
// shortcut relies on. The package is installed on first use per-project.
func login(args []string, env Environment) error {
	if len(args) < 1 {
		printLoginUsage()
		return nil
	}
	var slug, user string
	i := 0
	for i < len(args) {
		var err error
		switch args[i] {
		case "--user":
			user, i, err = nextArg(args, i)
			if err != nil {
				return err
			}
		default:
			if !strings.HasPrefix(args[i], "-") {
				slug = args[i]
			}
		}
		i++
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	if user == "" {
		if m, err := loadMeta(dir); err == nil && m.AdminUser != "" {
			user = m.AdminUser
		} else {
			user = "wpdev"
		}
	}

	url, err := generateLoginURL(dir, user, env)
	if err != nil {
		return err
	}

	output.Success("one-time login link for %q (%s)", slug, user)
	fmt.Println("  " + url)
	return nil
}