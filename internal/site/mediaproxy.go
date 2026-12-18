package site

import (
	"embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"wpdev/internal/output"
	"wpdev/internal/validate"
)

//go:embed templates/wpdev-media-proxy.php templates/wpdev-magic-login.php
var templatesFS embed.FS

const mediaProxyFileName = "wpdev-media-proxy.php"
const magicLoginFileName = "wpdev-magic-login.php"

func printMediaProxyUsage() {
	output.Usage(
		"Usage: wpdev site media-proxy <set|show|remove> <slug> [url]",
		"",
		"Subcommands:",
		"  set <slug> <url>   redirect missing uploads to <url> (must start with http:// or https://)",
		"  show <slug>        print the currently configured proxy URL, if any",
		"  remove <slug>      stop proxying, remove the mu-plugin",
	)
}

func printMediaProxySetUsage() {
	output.Usage(
		"Usage: wpdev site media-proxy set <slug> <url>",
		"",
		"Example:",
		"  wpdev site media-proxy set myblog https://production.example.com",
	)
}

func printMediaProxyShowUsage() {
	output.Usage("Usage: wpdev site media-proxy show <slug>")
}

func printMediaProxyRemoveUsage() {
	output.Usage("Usage: wpdev site media-proxy remove <slug>")
}

// mediaProxyCmd dispatches `wpdev site media-proxy <set|show|remove>`.
func mediaProxyCmd(args []string) error {
	if len(args) == 0 {
		printMediaProxyUsage()
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "set":
		return mediaProxySet(rest)
	case "show":
		return mediaProxyShow(rest)
	case "remove":
		return mediaProxyRemove(rest)
	default:
		printMediaProxyUsage()
		fmt.Printf("\nUnrecognized subcommand: %s\n", sub)
		return nil
	}
}

func mediaProxySet(args []string) error {
	if len(args) < 2 {
		printMediaProxySetUsage()
		return nil
	}
	slug, url := args[0], args[1]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	if err := validateMediaProxyURL(url); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	if err := writeMediaProxyPlugin(dir, url); err != nil {
		return err
	}

	m, err := loadMeta(dir)
	if err != nil {
		m = &meta{Slug: slug}
	}
	m.MediaProxy = url
	if err := saveMeta(dir, *m); err != nil {
		output.Warn("could not save site metadata: %v", err)
	}

	output.Success("media proxy for %q set to %s", slug, url)
	return nil
}

func mediaProxyShow(args []string) error {
	if len(args) < 1 {
		printMediaProxyShowUsage()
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
	m, err := loadMeta(dir)
	if err != nil || m.MediaProxy == "" {
		fmt.Printf("No media proxy configured for %q\n", slug)
		return nil
	}
	fmt.Printf("Media proxy for %q: %s\n", slug, m.MediaProxy)
	return nil
}

func mediaProxyRemove(args []string) error {
	if len(args) < 1 {
		printMediaProxyRemoveUsage()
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
	if err := removeMediaProxyPlugin(dir); err != nil {
		return err
	}

	m, err := loadMeta(dir)
	if err == nil {
		m.MediaProxy = ""
		if err := saveMeta(dir, *m); err != nil {
			output.Warn("could not save site metadata: %v", err)
		}
	}

	output.Success("media proxy removed from %q", slug)
	return nil
}

func validateMediaProxyURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid media proxy URL %q — must be an http:// or https:// URL with a host", raw)
	}
	return nil
}

// phpSingleQuoted escapes s for use inside a single-quoted PHP string.
func phpSingleQuoted(s string) string {
	return strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s)
}

// writeMediaProxyPlugin drops a small mu-plugin into the site that
// 302-redirects any request under /wp-content/uploads/ that 404s locally
// to the same path on the remote (typically production) domain — nothing
// is fetched, streamed, or written to disk by this site. A real local
// upload is never touched by this — it already exists on disk, so the
// file_exists() check short-circuits before any redirect happens. Works
// identically under nginx-fpm and apache-fpm since it's pure PHP, no
// webserver config needed.
func writeMediaProxyPlugin(dir, proxyURL string) error {
	muDir := filepath.Join(dir, "wp-content", "mu-plugins")
	if err := os.MkdirAll(muDir, 0o755); err != nil {
		return fmt.Errorf("could not create mu-plugins dir: %w", err)
	}
	tmpl, err := templatesFS.ReadFile("templates/" + mediaProxyFileName)
	if err != nil {
		return fmt.Errorf("could not read embedded media-proxy template: %w", err)
	}
	content := strings.ReplaceAll(string(tmpl), "{{PROXY_URL}}", phpSingleQuoted(strings.TrimRight(proxyURL, "/")))
	path := filepath.Join(muDir, mediaProxyFileName)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("could not write mu-plugin: %w", err)
	}
	return ensureMuPluginsGitignored(dir)
}

func removeMediaProxyPlugin(dir string) error {
	path := filepath.Join(dir, "wp-content", "mu-plugins", mediaProxyFileName)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("could not remove mu-plugin: %w", err)
	}
	return nil
}
