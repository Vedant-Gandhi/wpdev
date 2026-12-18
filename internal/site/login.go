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

// The PHP plugin only accepts 48 hex characters, so keep the two in step.
func generateLoginToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("could not generate login token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// PHP notices can surround these in wp-cli's output, so we search for them.
const (
	loginOK     = "wpdev-login:ok"
	loginNoUser = "wpdev-login:no-user"
)

func loginSnippet(user, token string) string {
	// Encoding the name stops it from being run as PHP.
	encoded := base64.StdEncoding.EncodeToString([]byte(user))
	return fmt.Sprintf(`$n = base64_decode('%s');
$u = is_numeric($n) ? get_user_by('id', (int) $n) : (is_email($n) ? get_user_by('email', $n) : get_user_by('login', $n));
if (!$u) { echo "\n%s\n"; return; }
if (set_transient('wpdev_login_%s', ['user_id' => $u->ID], %d)) { echo "\n%s\n"; }`,
		encoded, loginNoUser, token, magicLoginTokenTTLSeconds, loginOK)
}

// We use our own mu-plugin because wp-cli's login package often fails to install.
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
