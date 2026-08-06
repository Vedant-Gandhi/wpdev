package site

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"wpdev/internal/output"
	"wpdev/internal/validate"
)

// magicLoginTokenTTLSeconds is how long a generated login link stays
// valid — matches wp-cli-login-command's own default (15 minutes), the
// tool this replaces.
const magicLoginTokenTTLSeconds = 900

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

// ensureMagicLoginPlugin writes the magic-login mu-plugin if it isn't
// already there — just an os.Stat, no network call, so it's cheap
// enough to check unconditionally every time a login link is generated.
// This is also what makes login "just work" again after the plugin gets
// wiped by a fresh git clone of a version-controlled wp-content: the
// very next login link generation re-creates it automatically, no
// separate step needed (though 'wpdev site repair' exists too, for
// restoring it without generating a link).
func ensureMagicLoginPlugin(dir string) error {
	path := filepath.Join(dir, "wp-content", "mu-plugins", magicLoginFileName)
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return writeMagicLoginPlugin(dir)
}

func writeMagicLoginPlugin(dir string) error {
	muDir := filepath.Join(dir, "wp-content", "mu-plugins")
	if err := os.MkdirAll(muDir, 0o755); err != nil {
		return fmt.Errorf("could not create mu-plugins dir: %w", err)
	}
	tmpl, err := templatesFS.ReadFile("templates/" + magicLoginFileName)
	if err != nil {
		return fmt.Errorf("could not read embedded magic-login template: %w", err)
	}
	path := filepath.Join(muDir, magicLoginFileName)
	if err := os.WriteFile(path, tmpl, 0o644); err != nil {
		return fmt.Errorf("could not write mu-plugin: %w", err)
	}
	return ensureMuPluginsGitignored(dir)
}

// generateLoginToken returns a 24-byte (48 hex char) random token —
// must match the mu-plugin's own preg_match('/^[a-f0-9]{48}$/') check.
func generateLoginToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("could not generate login token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// generateLoginURL creates a one-time, passwordless login link for user
// on the site at dir, using wpdev's own magic-login mu-plugin (see
// templates/wpdev-magic-login.php) rather than any wp-cli package —
// wp-cli/login-command isn't in wp-cli's own package index, so
// installing it by name 404s, and installing it by Git URL isn't
// reliable in every environment either (e.g. no outbound GitHub
// access). Both `wp eval` and `wp user get` used here are core wp-cli
// commands, bundled by default — no package install of any kind
// required.
func generateLoginURL(slug, dir, user string, env Environment) (string, error) {
	if err := ensureMagicLoginPlugin(dir); err != nil {
		return "", err
	}

	idOut, err := env.WPOutput(dir, []string{"user", "get", user, "--field=ID"})
	if err != nil {
		return "", fmt.Errorf("could not find user %q (does it exist, is the site running?): %w", user, err)
	}
	id := strings.TrimSpace(idOut)
	if _, err := strconv.Atoi(id); err != nil {
		return "", fmt.Errorf("could not resolve user %q to a numeric ID (got %q)", user, id)
	}

	token, err := generateLoginToken()
	if err != nil {
		return "", err
	}

	// id is a wp-cli-verified integer and token is our own hex string —
	// both safe to interpolate directly, no user-controlled content
	// reaches this PHP snippet.
	evalCode := fmt.Sprintf("set_transient('wpdev_login_%s', ['user_id' => %s], %d);", token, id, magicLoginTokenTTLSeconds)
	if err := env.WP(dir, []string{"eval", evalCode}); err != nil {
		return "", fmt.Errorf("could not create login token (is the site running?): %w", err)
	}

	return fmt.Sprintf("https://%s.ddev.site/?wpdev_login_token=%s", slug, token), nil
}

// login generates a one-time magic login URL (no password needed) using
// wpdev's own magic-login mu-plugin — see generateLoginURL.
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

	url, err := generateLoginURL(slug, dir, user, env)
	if err != nil {
		return err
	}

	output.Success("one-time login link for %q (%s)", slug, user)
	fmt.Println("  " + url)
	return nil
}