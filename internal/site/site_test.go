package site

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSnapshotNamesCannotEscape(t *testing.T) {
	home, _ := sandbox(t)
	keep := filepath.Join(home, ".wpdev", "snapshots", "other", "keep", "db.sql.gz")
	mine := filepath.Join(home, ".wpdev", "snapshots", "blog", "s1", "db.sql.gz")
	write(t, keep, "x")
	write(t, mine, "x")
	makeSite(t, "blog")

	for _, name := range []string{"", ".", "..", "../..", "../../..", "a/b", "/etc"} {
		for _, args := range [][]string{{"delete", "blog", name}, {"restore", "blog", name}} {
			if err := snapshotCmd(args, &fakeEnv{}); err == nil {
				t.Errorf("snapshot %v: expected an error", args)
			}
		}
	}
	read(t, keep)
	read(t, mine)

	if err := snapshotCmd([]string{"delete", "blog", "s1"}, &fakeEnv{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(mine)); !os.IsNotExist(err) {
		t.Error("s1 should be gone")
	}
	read(t, keep)
}

func TestRestoreWithDamagedArchiveChangesNothing(t *testing.T) {
	home, _ := sandbox(t)
	dir := makeSite(t, "blog")
	upload := filepath.Join(dir, "wp-content", "uploads", "a.txt")
	write(t, upload, "current")
	snap := filepath.Join(home, ".wpdev", "snapshots", "blog", "s1")
	write(t, filepath.Join(snap, "db.sql.gz"), "x")
	write(t, filepath.Join(snap, "uploads.tar.gz"), "not a tar file")

	old := confirm
	confirm = func(string) bool { return true }
	defer func() { confirm = old }()

	env := &fakeEnv{}
	if err := snapshotCmd([]string{"restore", "blog", "s1"}, env); err == nil {
		t.Fatal("expected an error")
	}
	if env.called("import") {
		t.Error("database was imported despite the damaged archive")
	}
	if got := read(t, upload); got != "current" {
		t.Errorf("uploads changed: %q", got)
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	sandbox(t)
	dir := makeSite(t, "blog")
	uploads := filepath.Join(dir, "wp-content", "uploads")
	write(t, filepath.Join(uploads, "a.txt"), "saved")
	if err := snapshotCmd([]string{"create", "blog", "s1"}, &fakeEnv{}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(uploads, "a.txt"), "changed")
	write(t, filepath.Join(uploads, "new.txt"), "added later")
	// The fake doesn't write a dump, so put one where restore expects it.
	snap, err := snapshotDir("blog", "s1")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(snap, "db.sql.gz"), "x")

	old := confirm
	confirm = func(string) bool { return true }
	defer func() { confirm = old }()
	if err := snapshotCmd([]string{"restore", "blog", "s1"}, &fakeEnv{}); err != nil {
		t.Fatal(err)
	}

	if got := read(t, filepath.Join(uploads, "a.txt")); got != "saved" {
		t.Errorf("a.txt = %q", got)
	}
	if _, err := os.Stat(filepath.Join(uploads, "new.txt")); !os.IsNotExist(err) {
		t.Error("new.txt should be gone")
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "wp-content"))
	if len(entries) != 1 {
		t.Errorf("staging left behind: %v", entries)
	}
}

func TestDatabasePathsAreRelativeToTheCaller(t *testing.T) {
	sandbox(t)
	makeSite(t, "blog")
	cwd := t.TempDir()
	t.Chdir(cwd)
	cwd, _ = os.Getwd() // resolves symlinks in the temp path
	write(t, filepath.Join(cwd, "dump.sql"), "x")

	env := &fakeEnv{}
	if err := dbCmd([]string{"export", "blog", "out.sql.gz"}, env); err != nil {
		t.Fatal(err)
	}
	if err := dbCmd([]string{"import", "blog", "./dump.sql", "--search-replace", "old.com,new.com"}, env); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"export " + filepath.Join(cwd, "out.sql.gz"),
		"import " + filepath.Join(cwd, "dump.sql"),
		"wp search-replace old.com new.com --all-tables --precise",
	}
	if !slices.Equal(env.calls, want) {
		t.Errorf("calls = %q, want %q", env.calls, want)
	}
}

func TestSearchReplaceRejectsFlagLikeValues(t *testing.T) {
	sandbox(t)
	makeSite(t, "blog")
	env := &fakeEnv{}
	if err := dbCmd([]string{"import", "blog", "d.sql", "--search-replace", "--path=/,x"}, env); err == nil {
		t.Fatal("expected an error")
	}
	if len(env.calls) != 0 {
		t.Errorf("calls = %q", env.calls)
	}
}

func TestDumpExtension(t *testing.T) {
	for url, want := range map[string]string{
		"https://x.test/a.sql.gz?sig=a.b/c": ".sql.gz",
		"https://x.test/a.zip?token=1.2":    ".zip",
		"https://x.test/dl?file=a.sql.gz":   ".sql",
		"https://x.test/backup.TAR.GZ":      ".tar.gz",
		"https://example.com/download":      ".sql",
	} {
		if got := dumpExtension(url); got != want {
			t.Errorf("dumpExtension(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestURLReplacements(t *testing.T) {
	got := urlReplacements("https://a.ddev.site:33001", "https://b.ddev.site:33001")
	want := [][2]string{
		{"https://a.ddev.site:33001", "https://b.ddev.site:33001"},
		{"https://a.ddev.site", "https://b.ddev.site:33001"},
		{"//a.ddev.site", "//b.ddev.site"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := urlReplacements("https://a.ddev.site", "https://b.ddev.site"); len(got) != 2 {
		t.Errorf("default ports: got %q", got)
	}
}

func TestMediaProxyURLIsEscaped(t *testing.T) {
	dir := t.TempDir()
	if err := writeMediaProxyPlugin(dir, `https://exa'mple.com\`); err != nil {
		t.Fatal(err)
	}
	php := read(t, filepath.Join(dir, "wp-content", "mu-plugins", mediaProxyFileName))
	if !strings.Contains(php, `esc_url_raw('https://exa\'mple.com\\')`) {
		t.Errorf("URL not escaped:\n%s", php)
	}
	for _, bad := range []string{"https://", "ftp://x.test", "x.test"} {
		if validateMediaProxyURL(bad) == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestLoginLinkSurvivesPHPNotices(t *testing.T) {
	env := &fakeEnv{wpOutput: "Deprecated: something in phar on line 369\n\n" + loginOK + "\n"}
	url, err := generateLoginURL("https://a.ddev.site:33001", t.TempDir(), "o'brien", env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, "https://a.ddev.site:33001/?wpdev_login_token=") {
		t.Errorf("url = %q", url)
	}
	if strings.Contains(env.calls[0], "o'brien") {
		t.Error("user name reached PHP unencoded")
	}

	env = &fakeEnv{wpOutput: loginNoUser}
	if _, err := generateLoginURL("https://a.ddev.site", t.TempDir(), "nobody", env); err == nil {
		t.Error("unknown user should be an error")
	}
}

func TestOutdatedLoginPluginIsRewritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wp-content", "mu-plugins", magicLoginFileName)
	write(t, path, "<?php // old")
	if err := ensureMagicLoginPlugin(dir); err != nil {
		t.Fatal(err)
	}
	if read(t, path) == "<?php // old" {
		t.Error("plugin not updated")
	}
}

func TestCreateUsesReportedURLAndNewestBuildablePHP(t *testing.T) {
	sandbox(t)
	env := &fakeEnv{wpOutput: loginOK}
	if err := create([]string{"blog", "-y", "--no-phpmyadmin"}, env, fakeVersions{}); err != nil {
		t.Fatal(err)
	}
	if !env.called("configure 8.5") {
		t.Errorf("calls = %q", env.calls)
	}
	if !env.called("wp core install --url=https://blog.ddev.site:33001") {
		t.Errorf("calls = %q", env.calls)
	}
	// Writing wp-config.php would drop ddev's live URL settings.
	if env.called("wp config create") {
		t.Error("wp-config.php must be left to ddev")
	}
}

func TestCreateAcceptsAnyBuildablePHP(t *testing.T) {
	sandbox(t)
	env := &fakeEnv{wpOutput: loginOK}
	if err := create([]string{"blog", "-y", "--php", "8.2", "--no-phpmyadmin"}, env, fakeVersions{}); err != nil {
		t.Fatal(err)
	}
}

func TestFailedCreateLeavesNothingBehind(t *testing.T) {
	sandbox(t)
	env := &fakeEnv{failOn: "start"}
	if err := create([]string{"blog", "-y"}, env, fakeVersions{}); err == nil {
		t.Fatal("expected an error")
	}
	if !env.called("delete") {
		t.Error("ddev project not deleted")
	}
	if _, err := os.Stat(siteDir("blog")); !os.IsNotExist(err) {
		t.Error("directory left behind")
	}
}

func TestCreateRefusesATakenProjectName(t *testing.T) {
	sandbox(t)
	env := &fakeEnv{projects: map[string]string{"blog": "/elsewhere/blog"}}
	if err := create([]string{"blog", "-y"}, env, fakeVersions{}); err == nil {
		t.Fatal("expected an error")
	}
	if len(env.calls) != 0 {
		t.Errorf("must not touch the other project, calls = %q", env.calls)
	}
}
