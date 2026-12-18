package site

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/versions"
)

type fakeEnv struct {
	calls    []string
	status   map[string]ddev.SiteStatus
	wpOutput string
	failOn   string // a call with this prefix returns an error
	projects map[string]string
	database map[string]string // wp output keyed by a fragment of the command
	options  []ddev.ConfigureOptions
}

func (f *fakeEnv) record(parts ...string) error {
	call := strings.Join(parts, " ")
	f.calls = append(f.calls, call)
	if f.failOn != "" && strings.HasPrefix(call, f.failOn) {
		return errors.New("boom")
	}
	return nil
}

func (f *fakeEnv) called(prefix string) bool {
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func (f *fakeEnv) Configure(dir string, o ddev.ConfigureOptions) error {
	if err := os.MkdirAll(filepath.Join(dir, ".ddev"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ".ddev", "config.yaml"), nil, 0o644); err != nil {
		return err
	}
	f.options = append(f.options, o)
	return f.record("configure", o.PHPVersion)
}
func (f *fakeEnv) Start(string) error   { return f.record("start") }
func (f *fakeEnv) Stop(string) error    { return f.record("stop") }
func (f *fakeEnv) Delete(string) error  { return f.record("delete") }
func (f *fakeEnv) Restart(string) error { return f.record("restart") }
func (f *fakeEnv) SSH(string) error     { return f.record("ssh") }
func (f *fakeEnv) Exec(_ string, a []string) error {
	return f.record(append([]string{"exec"}, a...)...)
}
func (f *fakeEnv) WP(dir string, a []string) error {
	// A real export leaves its dump in the project folder.
	if len(a) > 2 && a[0] == "db" && a[1] == "export" {
		if err := os.WriteFile(filepath.Join(dir, a[2]), []byte("-- dump"), 0o644); err != nil {
			return err
		}
	}
	return f.record(append([]string{"wp"}, a...)...)
}
func (f *fakeEnv) ImportDB(_, src string) error     { return f.record("import", src) }
func (f *fakeEnv) ExportDB(_, dest string) error    { return f.record("export", dest) }
func (f *fakeEnv) AddOn(_, name string) error       { return f.record("addon", name) }
func (f *fakeEnv) RemoveAddOn(_, name string) error { return f.record("rmaddon", name) }
func (f *fakeEnv) Ready() error                     { return nil }
func (f *fakeEnv) Sync(string) error                { return nil }
func (f *fakeEnv) SupportedPHPVersions() ([]string, error) {
	return []string{"8.2", "8.3", "8.4", "8.5"}, nil
}
func (f *fakeEnv) WPOutput(_ string, a []string) (string, error) {
	err := f.record(append([]string{"wp"}, a...)...)
	for fragment, out := range f.database {
		if strings.Contains(strings.Join(a, " "), fragment) {
			return out, err
		}
	}
	return f.wpOutput, err
}
func (f *fakeEnv) Status(dir string) (ddev.SiteStatus, error) {
	if s, ok := f.status[filepath.Base(dir)]; ok {
		return s, nil
	}
	return ddev.SiteStatus{Status: "running", PrimaryURL: "https://" + filepath.Base(dir) + ".ddev.site:33001"}, nil
}
func (f *fakeEnv) ProjectDir(name string) (string, bool, error) {
	d, ok := f.projects[name]
	return d, ok, nil
}

type fakeVersions struct{ *versions.Versions }

func (fakeVersions) BuildablePHP(versions.Environment) ([]string, error) {
	return []string{"8.5", "8.4", "8.3", "8.2"}, nil
}
func (fakeVersions) WordPress() ([]string, error) { return []string{"7.2"}, nil }

func sandbox(t *testing.T) (home, sites string) {
	t.Helper()
	home, sites = t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WPDEV_SITES_ROOT", sites)
	return home, sites
}

func makeSite(t *testing.T, slug string) string {
	t.Helper()
	dir := siteDir(slug)
	if err := os.MkdirAll(filepath.Join(dir, ".ddev"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
