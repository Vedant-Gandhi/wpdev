package uninstall

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeEnv struct{ fail string }

func (f fakeEnv) Ready() error { return nil }
func (f fakeEnv) Delete(dir string) error {
	if f.fail != "" && strings.HasSuffix(dir, f.fail) {
		return errors.New("boom")
	}
	return nil
}

func TestPurgeOnlyRemovesSites(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"a/.ddev", "stuck/.ddev", "notes"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if purgeSites(root, fakeEnv{fail: "stuck"}) {
		t.Error("a failed delete must be reported")
	}
	if _, err := os.Stat(filepath.Join(root, "a")); !os.IsNotExist(err) {
		t.Error("site a should be gone")
	}
	for _, kept := range []string{"stuck", "notes"} {
		if _, err := os.Stat(filepath.Join(root, kept)); err != nil {
			t.Errorf("%s should be kept: %v", kept, err)
		}
	}
}
