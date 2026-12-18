package site

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"wpdev/internal/project"
)

func networkConfig(domain string, subdomains bool) string {
	install := "false"
	if subdomains {
		install = "true"
	}
	return "<?php\ndefine( 'WP_ALLOW_MULTISITE', true );\ndefine( 'MULTISITE', true );\n" +
		"define( 'SUBDOMAIN_INSTALL', " + install + " );\ndefine( 'DOMAIN_CURRENT_SITE', '" + domain + "' );\n"
}

func TestReadNetwork(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "wp-config.php")

	write(t, config, "<?php\ndefine( 'WP_ALLOW_MULTISITE', true );\n// define( 'MULTISITE', true );\n")
	if _, ok := project.ReadNetwork(dir); ok {
		t.Error("a single site was read as a network")
	}
	for _, subdomains := range []bool{true, false} {
		write(t, config, networkConfig("a.ddev.site:33001", subdomains))
		n, ok := project.ReadNetwork(dir)
		want := project.Subdirectory
		if subdomains {
			want = project.Subdomain
		}
		if !ok || n.Type != want || n.Domain != "a.ddev.site:33001" {
			t.Errorf("got %+v %v", n, ok)
		}
	}
}

func TestCreateNetwork(t *testing.T) {
	for _, tc := range []struct {
		args      []string
		subdomain bool
	}{
		{[]string{"--multisite"}, true},
		{[]string{"--multisite-type", "subdomain"}, true},
		{[]string{"--multisite-type", "subdirectory"}, false},
	} {
		sandbox(t)
		env := &fakeEnv{wpOutput: loginOK}
		args := append([]string{"blog", "-y", "--no-phpmyadmin"}, tc.args...)
		if err := create(args, env, fakeVersions{}); err != nil {
			t.Fatal(err)
		}
		install := env.calls[slices.IndexFunc(env.calls, func(c string) bool {
			return strings.HasPrefix(c, "wp core multisite-install")
		})]
		if strings.Contains(install, "--subdomains") != tc.subdomain {
			t.Errorf("%v: %s", tc.args, install)
		}
		if got := len(env.options[0].AdditionalHostnames) == 1; got != tc.subdomain {
			t.Errorf("%v: hostnames = %q", tc.args, env.options[0].AdditionalHostnames)
		}
		read(t, filepath.Join(siteDir("blog"), "wp-content", "mu-plugins", multisiteFileName))
		// Only subdirectory networks need rules, and a restart to load them.
		if env.called("restart") == tc.subdomain {
			t.Errorf("%v: calls = %q", tc.args, env.calls)
		}
	}
}

func TestCreateRejectsBadNetworkFlags(t *testing.T) {
	sandbox(t)
	for _, args := range [][]string{
		{"blog", "-y", "--multisite-type", "folders"},
		{"blog", "-y", "--no-multisite", "--multisite-type", "subdomain"},
	} {
		env := &fakeEnv{}
		if err := create(args, env, fakeVersions{}); err == nil || len(env.calls) != 0 {
			t.Errorf("%v: err = %v, calls = %q", args, err, env.calls)
		}
	}
}

func TestMapDomains(t *testing.T) {
	pairs, unmapped := mapDomains("www.prod.com", "a.ddev.site:33001",
		[]string{"www.prod.com", "prod.com", "shop.prod.com", "other.net", "x'.prod.com"})
	want := [][2]string{
		{"www.prod.com", "a.ddev.site:33001"},
		{"prod.com", "a.ddev.site:33001"},
		{"shop.prod.com", "shop.a.ddev.site:33001"},
	}
	if !slices.Equal(pairs, want) {
		t.Errorf("pairs = %q", pairs)
	}
	if !slices.Equal(unmapped, []string{"other.net", "x'.prod.com"}) {
		t.Errorf("unmapped = %q", unmapped)
	}
	// Losing the port again, as when ddev gets the default ones back.
	pairs, _ = mapDomains("a.ddev.site:33001", "a.ddev.site", []string{"shop.a.ddev.site:33001"})
	want = [][2]string{{"a.ddev.site:33001", "a.ddev.site"}, {"shop.a.ddev.site:33001", "shop.a.ddev.site"}}
	if !slices.Equal(pairs, want) {
		t.Errorf("pairs = %q", pairs)
	}
}

func TestImportMovesTheNetworkHere(t *testing.T) {
	sandbox(t)
	dir := makeSite(t, "blog")
	write(t, filepath.Join(dir, "wp-config.php"), networkConfig("blog.ddev.site:33001", true))
	dump := filepath.Join(t.TempDir(), "d.sql")
	write(t, dump, "x")

	env := &fakeEnv{database: map[string]string{
		"table_prefix": "Deprecated: noise\nwp_\n",
		"wp_site":      "wpdev-domain:prod.com",
		"DISTINCT":     "wpdev-domain:prod.com\nwpdev-domain:shop.prod.com",
	}}
	if err := dbCmd([]string{"import", "blog", dump}, env); err != nil {
		t.Fatal(err)
	}

	var moves []string
	for _, c := range env.calls {
		if strings.HasPrefix(c, "wp config set") || strings.HasPrefix(c, "wp search-replace") || strings.Contains(c, "UPDATE") {
			moves = append(moves, c)
		}
	}
	load := " --all-tables --precise --url=https://prod.com --skip-plugins --skip-themes"
	want := []string{
		"wp config set DOMAIN_CURRENT_SITE prod.com",
		"wp search-replace //prod.com //blog.ddev.site:33001" + load,
		"wp search-replace //shop.prod.com //shop.blog.ddev.site:33001" + load,
		"wp db query UPDATE wp_blogs SET domain='blog.ddev.site:33001' WHERE domain='prod.com'",
		"wp db query UPDATE wp_site SET domain='blog.ddev.site:33001' WHERE domain='prod.com'",
		"wp db query UPDATE wp_blogs SET domain='shop.blog.ddev.site:33001' WHERE domain='shop.prod.com'",
		"wp db query UPDATE wp_site SET domain='shop.blog.ddev.site:33001' WHERE domain='shop.prod.com'",
		"wp config set DOMAIN_CURRENT_SITE blog.ddev.site:33001",
	}
	if !slices.Equal(moves, want) {
		t.Errorf("got:\n%s", strings.Join(moves, "\n"))
	}
}

func TestSingleSiteImportIntoNetworkFails(t *testing.T) {
	sandbox(t)
	dir := makeSite(t, "blog")
	write(t, filepath.Join(dir, "wp-config.php"), networkConfig("blog.ddev.site:33001", true))
	dump := filepath.Join(t.TempDir(), "d.sql")
	write(t, dump, "x")

	env := &fakeEnv{database: map[string]string{"table_prefix": "wp_", "wp_site": ""}}
	if err := dbCmd([]string{"import", "blog", dump}, env); err == nil {
		t.Error("expected an error")
	}
}

func TestHtaccessKeepsOtherRules(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".htaccess")
	write(t, path, "# mine\n# BEGIN WordPress\nold\n# END WordPress\n# also mine\n")
	for range 2 {
		if err := writeHtaccess(dir, project.Subdirectory); err != nil {
			t.Fatal(err)
		}
	}
	got := read(t, path)
	for _, want := range []string{"# mine", "# also mine", "wp-(content|admin|includes)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "old") || strings.Count(got, "# BEGIN WordPress") != 1 {
		t.Errorf("block not replaced:\n%s", got)
	}
}
