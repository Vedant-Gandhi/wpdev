package site

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"wpdev/internal/output"
	"wpdev/internal/project"
)

const (
	multisiteFileName = "wpdev-multisite.php"
	nginxRulesName    = "wpdev-multisite.conf"
)

// installNetwork installs WordPress as a multisite network at siteURL.
func installNetwork(env Environment, dir, netType, siteURL string, installArgs []string) error {
	args := append([]string{"core", "multisite-install", "--url=" + siteURL, "--skip-email"}, installArgs...)
	if netType == project.Subdomain {
		args = append(args, "--subdomains")
	}
	if err := env.WP(dir, args); err != nil {
		return err
	}
	return protectNetworkConfig(env, dir)
}

// protectNetworkConfig removes the marker that lets ddev overwrite wp-config.php.
// It syncs first, so the file is read as the container just wrote it.
func protectNetworkConfig(env Environment, dir string) error {
	if err := env.Sync(dir); err != nil {
		return err
	}
	changed, err := project.KeepNetworkConfig(dir)
	if err != nil || !changed {
		return err
	}
	return env.Sync(dir)
}

// writeNetworkFiles adds the rewrite rules and plugin a network needs.
func writeNetworkFiles(dir, netType, webserver string) error {
	if err := writeMultisitePlugin(dir); err != nil {
		return err
	}
	if webserver == "apache-fpm" {
		return writeHtaccess(dir, netType)
	}
	if netType != project.Subdirectory {
		return nil
	}
	rules, err := templatesFS.ReadFile("templates/multisite-nginx.conf")
	if err != nil {
		return err
	}
	nginxDir := filepath.Join(dir, ".ddev", "nginx")
	if err := os.MkdirAll(nginxDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(nginxDir, nginxRulesName), rules, 0o644)
}

func writeMultisitePlugin(dir string) error {
	plugin, err := templatesFS.ReadFile("templates/" + multisiteFileName)
	if err != nil {
		return err
	}
	muDir := filepath.Join(dir, "wp-content", "mu-plugins")
	if err := os.MkdirAll(muDir, 0o755); err != nil {
		return fmt.Errorf("could not create mu-plugins dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(muDir, multisiteFileName), plugin, 0o644); err != nil {
		return fmt.Errorf("could not write mu-plugin: %w", err)
	}
	return ensureMuPluginsGitignored(dir)
}

var wordpressBlock = regexp.MustCompile(`(?s)# BEGIN WordPress.*?# END WordPress\n?`)

// writeHtaccess swaps in the WordPress block and keeps any other rules.
func writeHtaccess(dir, netType string) error {
	rules, err := templatesFS.ReadFile("templates/multisite-" + netType + ".htaccess")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, ".htaccess")
	current, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var updated []byte
	switch {
	case wordpressBlock.Match(current):
		updated = wordpressBlock.ReplaceAllLiteral(current, rules)
	case len(current) == 0:
		updated = rules
	default:
		updated = append(append(bytes.TrimRight(current, "\n"), '\n', '\n'), rules...)
	}
	return os.WriteFile(path, updated, 0o644)
}

// subsiteURLs lists every site in the network, main site included.
func subsiteURLs(env Environment, dir string) ([]string, error) {
	out, err := env.WPOutput(dir, []string{"site", "list", "--field=url"})
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "http") {
			urls = append(urls, line)
		}
	}
	return urls, nil
}

func networkAdminURL(siteURL string) string {
	return adminURL(siteURL) + "/network/"
}

var (
	validDomain    = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]+)?$`)
	validPrefix    = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	markedDomain   = regexp.MustCompile(`wpdev-domain:(\S+)`)
	markedPathSite = regexp.MustCompile(`wpdev-paths:([0-9]+)`)
)

type databaseNetwork struct {
	prefix  string
	domain  string   // the main site's
	domains []string // every domain in use
	kind    string   // empty when there are no subsites to tell it from
}

// readDatabaseNetwork asks the database itself, since WordPress may not load
// while the database and wp-config.php disagree.
func readDatabaseNetwork(env Environment, dir string) (databaseNetwork, error) {
	var n databaseNetwork
	out, err := env.WPOutput(dir, []string{"config", "get", "table_prefix"})
	if err != nil {
		return n, err
	}
	fields := strings.Fields(out)
	if len(fields) == 0 || !validPrefix.MatchString(fields[len(fields)-1]) {
		return n, fmt.Errorf("could not read the table prefix from wp-config.php")
	}
	n.prefix = fields[len(fields)-1]

	query := func(sql string) (string, error) {
		return env.WPOutput(dir, []string{"db", "query", sql, "--skip-column-names"})
	}
	out, err = query("SELECT CONCAT('wpdev-domain:', domain) FROM " + n.prefix + "site ORDER BY id LIMIT 1")
	m := markedDomain.FindStringSubmatch(out)
	if err != nil || m == nil {
		return n, fmt.Errorf("this database doesn't hold a multisite network")
	}
	n.domain = m[1]

	out, err = query("SELECT DISTINCT CONCAT('wpdev-domain:', domain) FROM " + n.prefix + "blogs")
	if err != nil {
		return n, err
	}
	for _, m := range markedDomain.FindAllStringSubmatch(out, -1) {
		n.domains = append(n.domains, m[1])
		if m[1] != n.domain {
			n.kind = project.Subdomain
		}
	}
	if n.kind == "" {
		out, err = query("SELECT CONCAT('wpdev-paths:', COUNT(*)) FROM " + n.prefix + "blogs WHERE path <> '/'")
		if err != nil {
			return n, err
		}
		if m := markedPathSite.FindStringSubmatch(out); m != nil && m[1] != "0" {
			n.kind = project.Subdirectory
		}
	}
	return n, nil
}

// mapDomains pairs each domain under oldMain with its place under newMain,
// and returns the ones that don't belong to it.
func mapDomains(oldMain, newMain string, domains []string) (pairs [][2]string, unmapped []string) {
	base := strings.TrimPrefix(oldMain, "www.")
	seen := map[string]bool{}
	for _, d := range append([]string{oldMain}, domains...) {
		if seen[d] {
			continue
		}
		seen[d] = true
		switch {
		case !validDomain.MatchString(d):
			unmapped = append(unmapped, d)
		case d == oldMain || d == base:
			if d != newMain {
				pairs = append(pairs, [2]string{d, newMain})
			}
		case strings.HasSuffix(d, "."+base):
			if moved := strings.TrimSuffix(d, base) + newMain; moved != d {
				pairs = append(pairs, [2]string{d, moved})
			}
		default:
			unmapped = append(unmapped, d)
		}
	}
	return pairs, unmapped
}

// alignNetwork moves a network to the address ddev serves it on. That's needed
// after importing or cloning a database, and when ddev's ports change.
func alignNetwork(env Environment, dir string) error {
	network, ok := project.ReadNetwork(dir)
	if !ok {
		return nil
	}
	status, err := env.Status(dir)
	if err != nil {
		return err
	}
	u, err := url.Parse(status.PrimaryURL)
	if err != nil || u.Host == "" {
		return fmt.Errorf("ddev did not report a URL for this site")
	}
	want := u.Host

	db, err := readDatabaseNetwork(env, dir)
	if err != nil {
		return err
	}
	current := db.domain
	if db.kind != "" && db.kind != network.Type {
		output.Warn("the database is a %s network but the site is set up for %s, so subsites won't load", db.kind, network.Type)
	}
	if current == want && network.Domain == want {
		return nil
	}
	if !validDomain.MatchString(current) {
		return fmt.Errorf("unexpected network domain %q in the database", current)
	}

	setDomain := func(d string) error {
		return env.WP(dir, []string{"config", "set", "DOMAIN_CURRENT_SITE", d})
	}
	// wp-cli can only load a network whose config matches its database.
	if err := setDomain(current); err != nil {
		return err
	}
	pairs, unmapped := mapDomains(current, want, db.domains)
	if len(pairs) > 0 {
		fmt.Printf("Moving the network from %s to %s...\n", current, want)
	}
	for _, p := range pairs {
		if err := env.WP(dir, []string{"search-replace", "//" + p[0], "//" + p[1], "--all-tables", "--precise",
			"--url=https://" + current, "--skip-plugins", "--skip-themes"}); err != nil {
			return err
		}
	}
	for _, p := range pairs {
		for _, table := range []string{db.prefix + "blogs", db.prefix + "site"} {
			sql := fmt.Sprintf("UPDATE %s SET domain='%s' WHERE domain='%s'", table, p[1], p[0])
			if err := env.WP(dir, []string{"db", "query", sql}); err != nil {
				return err
			}
		}
	}
	if len(unmapped) > 0 {
		output.Warn("these domains aren't under %s and were left alone: %s", current, strings.Join(unmapped, ", "))
	}
	if err := setDomain(want); err != nil {
		return err
	}
	return env.Sync(dir)
}
