package ddev

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseStatusServiceAddresses(t *testing.T) {
	s, err := parseStatus([]byte(`{"raw":{"status":"running","primary_url":"https://a.ddev.site:33001","services":{
		"redis":{"status":"running","full_name":"ddev-a-redis","exposed_ports":"6379"},
		"phpmyadmin":{"status":"running","full_name":"ddev-a-phpmyadmin","exposed_ports":"80",
			"http_url":"http://a.ddev.site:8036","https_url":"https://a.ddev.site:8037"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Services["redis"].Address(); got != "ddev-a-redis:6379" {
		t.Errorf("redis = %q", got)
	}
	if got := s.Services["phpmyadmin"].Address(); got != "https://a.ddev.site:8037" {
		t.Errorf("phpmyadmin = %q", got)
	}
}

func TestParseRelease(t *testing.T) {
	for in, want := range map[string]string{"v1.25.4": "v1.25.4", "v1.25.4-3-gabc123": "v1.25.4"} {
		got, err := parseRelease([]byte(`{"raw":{"DDEV version":"` + in + `"}}`))
		if err != nil || got != want {
			t.Errorf("parseRelease(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := parseRelease([]byte(`{"raw":{}}`)); err == nil {
		t.Error("missing version should be an error")
	}
}

func TestFindProject(t *testing.T) {
	list := []byte(`{"raw":[{"name":"blog","approot":"/a/blog"}]}`)
	if dir, ok, err := findProject(list, "blog"); err != nil || !ok || dir != "/a/blog" {
		t.Errorf("got %q %v %v", dir, ok, err)
	}
	if _, ok, _ := findProject(list, "shop"); ok {
		t.Error("shop should not be found")
	}
}

func TestConfigXDebug(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, ".ddev", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, ".ddev"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("config.yaml", "name: a\nxdebug_enabled: true\n# xdebug_enabled: false  # a comment\n")
	if !configXDebug(dir) {
		t.Error("enabled in config.yaml")
	}
	write("config.local.yaml", "xdebug_enabled: false\n")
	if configXDebug(dir) {
		t.Error("override should win")
	}
}

func TestConfigArgsHostnames(t *testing.T) {
	if got := configArgs(ConfigureOptions{}); slices.ContainsFunc(got, func(a string) bool {
		return strings.HasPrefix(a, "--additional-hostnames")
	}) {
		t.Errorf("unexpected hostnames: %q", got)
	}
	got := configArgs(ConfigureOptions{AdditionalHostnames: []string{"*.blog"}})
	if !slices.Contains(got, "--additional-hostnames=*.blog") {
		t.Errorf("got %q", got)
	}
}

func TestWPCommandKeepsArgumentsIntact(t *testing.T) {
	got := wpCommand([]string{"option", "update", "name", `It's $HOME "q" ; rm -rf /`, ""})
	if len(got) != 3 || got[0] != "exec" || got[1] != "-q" {
		t.Fatalf("got %q", got)
	}
	if !strings.Contains(got[2], `'It'\''s $HOME "q" ; rm -rf /' ''`) {
		t.Errorf("arguments not quoted: %s", got[2])
	}
	for _, want := range []string{"XDEBUG_MODE=off", "WP_DEBUG=false", "~E_DEPRECATED"} {
		if !strings.Contains(got[2], want) {
			t.Errorf("missing %q in %s", want, got[2])
		}
	}
}

func TestParseYAMLList(t *testing.T) {
	for name, tc := range map[string]struct {
		text string
		want []string
	}{
		"block":  {"name: a\nadditional_hostnames:\n    - '*.a'\n    - other\nadditional_fqdns: []\n", []string{"*.a", "other"}},
		"flow":   {"additional_hostnames: [\"*.a\", b]\n", []string{"*.a", "b"}},
		"empty":  {"additional_hostnames: []\nx: 1\n", nil},
		"absent": {"name: a\n", nil},
	} {
		got, _ := parseYAMLList(tc.text, "additional_hostnames")
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}
