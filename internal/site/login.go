package site

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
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
// already there, or is from an older wpdev. It only reads a local file, so
// it's cheap enough to check every time a login link is generated.
// This is also what makes login "just work" again after the plugin gets
// wiped by a fresh git clone of a version-controlled wp-content: the
// very next login link generation re-creates it automatically, no
// separate step needed (though 'wpdev site repair' exists too, for
// restoring it without generating a link).
func ensureMagicLoginPlugin(dir string) error {
	path := filepath.Join(dir, "wp-content", "mu-plugins", magicLoginFileName)
	tmpl, err := templatesFS.ReadFile("templates/" + magicLoginFileName)
	if err != nil {
		return fmt.Errorf("could not read embedded magic-login template: %w", err)
	}
	if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, tmpl) {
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

// Markers the token snippet prints. PHP or wp-cli may print deprecation
// notices around them, so the output is searched, never parsed as a whole.
const (
	loginOK     = "wpdev-login:ok"
	loginNoUser = "wpdev-login:no-user"
)

// loginSnippet is PHP that stores a one-time token for user, who may be
// given as an ID, email or login name, as wp-cli accepts.
func loginSnippet(user, token string) string {
	// Base64 keeps the user-supplied name from being read as PHP.
	encoded := base64.StdEncoding.EncodeToString([]byte(user))
	return fmt.Sprintf(`$n = base64_decode('%s');
$u = is_numeric($n) ? get_user_by('id', (int) $n) : (is_email($n) ? get_user_by('email', $n) : get_user_by('login', $n));
if (!$u) { echo "\n%s\n"; return; }
if (set_transient('wpdev_login_%s', ['user_id' => $u->ID], %d)) { echo "\n%s\n"; }`,
		encoded, loginNoUser, token, magicLoginTokenTTLSeconds, loginOK)
}

// generateLoginURL creates a one-time, passwordless login link for user on
// the site at dir, served at siteURL, using wpdev's own magic-login
// mu-plugin (see templates/wpdev-magic-login.php) rather than any wp-cli
// package — wp-cli/login-command isn't in wp-cli's own package index, so
// installing it by name 404s, and installing it by Git URL isn't reliable
// in every environment either. `wp eval` is a core wp-cli command.
func generateLoginURL(siteURL, dir, user string, env Environment) (string, error) {
	if err := ensureMagicLoginPlugin(dir); err != nil {
		return "", err
	}

	token, err := generateLoginToken()
	if err != nil {
		return "", err
	}

	out, err := env.WPOutput(dir, []string{"eval", loginSnippet(user, token)})
	if err != nil {
		return "", fmt.Errorf("could not create login token (is the site running?): %w", err)
	}
	switch {
	case strings.Contains(out, loginNoUser):
		return "", fmt.Errorf("could not find user %q", user)
	case !strings.Contains(out, loginOK):
		return "", fmt.Errorf("could not create login token, wp-cli said: %q", strings.TrimSpace(out))
	}

	return fmt.Sprintf("%s/?wpdev_login_token=%s", strings.TrimRight(siteURL, "/"), token), nil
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

	status, err := env.Status(dir)
	if err != nil {
		return err
	}
	if status.Status != "running" || status.PrimaryURL == "" {
		return fmt.Errorf("%q is not running — start it with: wpdev site start %s", slug, slug)
	}

	url, err := generateLoginURL(status.PrimaryURL, dir, user, env)
	if err != nil {
		return err
	}

	output.Success("one-time login link for %q (%s)", slug, user)
	fmt.Println("  " + url)
	return nil
}
