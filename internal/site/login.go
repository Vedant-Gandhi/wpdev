package site

import (
	"fmt"
	"strings"

	"wpdev/internal/ddev"
	"wpdev/internal/output"
	"wpdev/internal/validate"
)

// login generates a one-time magic login URL (no password needed) using
// the wp-cli/login-command package — the same trick VIP CLI's login
// shortcut relies on. The package is installed on first use per-project.
func login(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site login <slug> [--user <username>]")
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
			user = "admin"
		}
	}

	// Installing an already-installed package is a harmless no-op error in
	// wp-cli, so we don't treat a failure here as fatal — just try the
	// login command next regardless.
	_ = ddev.Run(dir, "wp", "package", "install", "wp-cli/login-command")

	// "--" stops wp-cli from parsing `user` as a flag if it happens to
	// start with a dash.
	url, err := ddev.Output(dir, "wp", "login", "create", "--url-only", "--", user)
	if err != nil {
		return fmt.Errorf("could not generate login link (is wp-cli/login-command installed?): %w", err)
	}
	url = strings.TrimSpace(url)

	output.Success("one-time login link for %q (%s)", slug, user)
	fmt.Println("  " + url)
	return nil
}