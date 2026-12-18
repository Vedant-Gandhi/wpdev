package site

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/project"
)

const subdomainSites = "Deprecated: noise\nblog_id,url\n1,https://blog.ddev.site\n2,https://shop.blog.ddev.site\n"

func makeNetwork(t *testing.T, slug string, subdomains bool) string {
	t.Helper()
	dir := makeSite(t, slug)
	write(t, filepath.Join(dir, "wp-config.php"), networkConfig(slug+".ddev.site", subdomains))
	return dir
}

func capture(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	fn()
	os.Stdout = old
	w.Close()
	out, _ := io.ReadAll(r)
	return string(out)
}

func TestSubsiteNames(t *testing.T) {
	for _, tc := range []struct{ url, netType, want string }{
		{"https://shop.blog.ddev.site:33001", project.Subdomain, "shop"},
		{"https://blog.ddev.site/shop/", project.Subdirectory, "shop"},
		{"https://blog.ddev.site/", project.Subdirectory, ""},
	} {
		if got := (subsite{URL: tc.url}).name(tc.netType); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.url, got, tc.want)
		}
	}
	sites := []subsite{{1, "https://blog.ddev.site"}, {2, "https://shop.blog.ddev.site"}}
	if s, err := findSubsite(sites, project.Subdomain, "shop"); err != nil || s.ID != 2 {
		t.Errorf("by name: %+v %v", s, err)
	}
	if s, err := findSubsite(sites, project.Subdomain, "2"); err != nil || s.ID != 2 {
		t.Errorf("by id: %+v %v", s, err)
	}
	if _, err := findSubsite(sites, project.Subdomain, "nope"); err == nil {
		t.Error("an unknown subsite should be an error")
	}
}

func TestSubsiteAddAndRemove(t *testing.T) {
	sandbox(t)
	makeNetwork(t, "blog", true)
	env := &fakeEnv{database: map[string]string{"site list": subdomainSites}}

	if err := subsiteCmd([]string{"add", "blog", "news", "--title", "Daily News"}, env); err != nil {
		t.Fatal(err)
	}
	if !env.called("wp site create --slug=news --title=Daily News") {
		t.Errorf("calls = %q", env.calls)
	}
	for _, bad := range []string{"Bad Name", "x-", "x'; drop", "UP"} {
		if err := subsiteCmd([]string{"add", "blog", bad}, env); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}

	if err := subsiteCmd([]string{"remove", "blog", "shop", "--force"}, env); err != nil {
		t.Fatal(err)
	}
	if !env.called("wp site delete 2 --yes") {
		t.Errorf("calls = %q", env.calls)
	}
	// The main site goes with the whole network, not through here.
	env.calls = nil
	if err := subsiteCmd([]string{"remove", "blog", "1", "--force"}, env); err == nil || env.called("wp site delete") {
		t.Errorf("main site: err = %v, calls = %q", err, env.calls)
	}
}

func TestSubsiteCommandsNeedARunningNetwork(t *testing.T) {
	sandbox(t)
	makeSite(t, "plain")
	if err := subsiteCmd([]string{"list", "plain"}, &fakeEnv{}); err == nil || !strings.Contains(err.Error(), "convert") {
		t.Errorf("single site: %v", err)
	}
	makeNetwork(t, "blog", true)
	stopped := &fakeEnv{status: map[string]ddev.SiteStatus{"blog": {Status: "stopped"}}}
	if err := subsiteCmd([]string{"list", "blog"}, stopped); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Errorf("stopped: %v", err)
	}
}

func TestExportOneSubsite(t *testing.T) {
	sandbox(t)
	dir := makeNetwork(t, "blog", true)
	env := &fakeEnv{database: map[string]string{
		"site list": subdomainSites,
		"db tables": "Deprecated: noise\nwp_2_posts,wp_2_options,bad;name\n",
	}}
	out := filepath.Join(t.TempDir(), "shop.sql.gz")
	if err := dbCmd([]string{"export", "blog", out, "--subsite", "shop"}, env); err != nil {
		t.Fatal(err)
	}

	if !env.called("wp db tables --scope=blog --url=https://shop.blog.ddev.site") {
		t.Errorf("calls = %q", env.calls)
	}
	var export string
	for _, c := range env.calls {
		if strings.HasPrefix(c, "wp db export") {
			export = c
		}
	}
	if !strings.HasSuffix(export, "--tables=wp_2_posts,wp_2_options") {
		t.Errorf("only valid table names should be passed: %q", export)
	}
	gz, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	r, err := gzip.NewReader(gz)
	if err != nil {
		t.Fatal(err)
	}
	if body, _ := io.ReadAll(r); !bytes.Equal(body, []byte("-- dump")) {
		t.Errorf("dump = %q", body)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".wpdev-export-*")); len(left) != 0 {
		t.Errorf("temporary dump left behind: %v", left)
	}
}

func TestListOnlyTheRequestedSite(t *testing.T) {
	sandbox(t)
	makeSite(t, "alpha")
	makeSite(t, "beta")
	env := &fakeEnv{status: map[string]ddev.SiteStatus{
		"alpha": {Status: "stopped", PrimaryURL: "https://alpha.ddev.site"},
		"beta":  {Status: "stopped", PrimaryURL: "https://beta.ddev.site"},
	}}

	both := capture(t, func() { _ = list(nil, env) })
	if !strings.Contains(both, "alpha") || !strings.Contains(both, "beta") {
		t.Errorf("both sites expected:\n%s", both)
	}
	one := capture(t, func() {
		if err := list([]string{"--slug", "beta"}, env); err != nil {
			t.Error(err)
		}
	})
	if !strings.Contains(one, "beta") || strings.Contains(one, "alpha") {
		t.Errorf("only beta expected:\n%s", one)
	}
	if err := list([]string{"--slug", "nope"}, env); err == nil {
		t.Error("an unknown slug should be an error")
	}
	if err := list([]string{"--slug", "../x"}, env); err == nil {
		t.Error("an invalid slug should be an error")
	}
}

func TestConvertSingleSiteToNetwork(t *testing.T) {
	for _, tc := range []struct {
		args      []string
		subdomain bool
	}{
		{[]string{"-y"}, true},
		{[]string{"-y", "--type", "subdirectory"}, false},
	} {
		sandbox(t)
		makeSite(t, "blog")
		env := &fakeEnv{status: map[string]ddev.SiteStatus{"blog": {
			Status: "running", PHPVersion: "8.4", Webserver: "nginx-fpm", Database: "mysql:8.0",
			PrimaryURL: "https://blog.ddev.site", AdditionalHostnames: []string{"mail.blog"},
		}}}
		if err := convert(append([]string{"blog"}, tc.args...), env); err != nil {
			t.Fatal(err)
		}

		snap := slices.IndexFunc(env.calls, func(c string) bool { return strings.HasPrefix(c, "export ") })
		conv := slices.IndexFunc(env.calls, func(c string) bool { return strings.HasPrefix(c, "wp core multisite-convert") })
		if snap < 0 || conv < 0 || snap > conv {
			t.Fatalf("a snapshot must come before the conversion: %q", env.calls)
		}
		if got := strings.Contains(env.calls[conv], "--subdomains"); got != tc.subdomain {
			t.Errorf("%v: %s", tc.args, env.calls[conv])
		}
		hostnames := []string(nil)
		if len(env.options) > 0 {
			hostnames = env.options[0].AdditionalHostnames
		}
		if tc.subdomain && !slices.Equal(hostnames, []string{"mail.blog", "*.blog"}) {
			t.Errorf("existing names must be kept: %q", hostnames)
		}
		if !tc.subdomain && len(env.options) != 0 {
			t.Errorf("subdirectory networks need no new hostnames: %+v", env.options)
		}
		if !env.called("restart") {
			t.Errorf("calls = %q", env.calls)
		}
	}
}

func TestConvertRefusals(t *testing.T) {
	sandbox(t)
	makeNetwork(t, "net", true)
	makeSite(t, "stopped")
	env := &fakeEnv{status: map[string]ddev.SiteStatus{"stopped": {Status: "stopped"}}}
	for _, args := range [][]string{
		{"net", "-y"},
		{"stopped", "-y"},
		{"stopped", "-y", "--type", "folders"},
	} {
		if err := convert(args, env); err == nil {
			t.Errorf("%v should fail", args)
		}
	}
	if env.called("wp core multisite-convert") || env.called("export") {
		t.Errorf("nothing should have been touched: %q", env.calls)
	}
}

func TestFailedConversionPointsToTheSnapshot(t *testing.T) {
	sandbox(t)
	makeSite(t, "blog")
	env := &fakeEnv{failOn: "wp core multisite-convert", status: map[string]ddev.SiteStatus{"blog": {
		Status: "running", PHPVersion: "8.4", Webserver: "nginx-fpm", Database: "mysql:8.0", PrimaryURL: "https://blog.ddev.site",
	}}}
	err := convert([]string{"blog", "-y"}, env)
	if err == nil || !strings.Contains(err.Error(), "snapshot restore blog before-multisite-") {
		t.Errorf("err = %v", err)
	}
}
