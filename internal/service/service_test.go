package service

import (
	"os"
	"path/filepath"
	"testing"

	"wpdev/internal/project"
)

type fakeEnv struct{}

func (fakeEnv) AddOn(string, string) error       { return nil }
func (fakeEnv) RemoveAddOn(string, string) error { return nil }
func (fakeEnv) Restart(string) error             { return nil }

func TestAddAndRemoveUpdateSavedDetails(t *testing.T) {
	t.Setenv("WPDEV_SITES_ROOT", t.TempDir())
	dir := project.Dir("blog")
	if err := os.MkdirAll(filepath.Join(dir, ".ddev"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := project.SaveMeta(dir, project.Meta{Slug: "blog"}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		verb string
		want bool
	}{{"add", true}, {"remove", false}} {
		if err := Run([]string{step.verb, "blog", "--service", "redis"}, fakeEnv{}); err != nil {
			t.Fatal(err)
		}
		m, err := project.LoadMeta(dir)
		if err != nil {
			t.Fatal(err)
		}
		if m.Redis != step.want {
			t.Errorf("after %s: redis = %v", step.verb, m.Redis)
		}
	}
}
