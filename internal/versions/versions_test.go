package versions

import (
	"slices"
	"testing"
	"time"
)

type memCache map[string][]string

func (m memCache) Get(k string, _ time.Duration) ([]string, bool) { v, ok := m[k]; return v, ok }
func (m memCache) Set(k string, v []string) error                 { m[k] = v; return nil }
func (m memCache) Delete(k string) error                          { delete(m, k); return nil }

type engine []string

func (e engine) SupportedPHPVersions() ([]string, error) { return e, nil }

// A release the engine can't build yet must not take up a place in the list.
func TestPHPChoicesAreNarrowedAfterFiltering(t *testing.T) {
	v := NewVersions(memCache{"php-releases": {"8.6", "8.5", "8.4", "8.3", "8.2", "7.4", "7.3", "7.2"}})
	buildable, err := v.BuildablePHP(engine{"7.2", "7.3", "7.4", "8.2", "8.3", "8.4", "8.5"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(buildable, "8.2") || slices.Contains(buildable, "8.6") {
		t.Errorf("buildable = %v", buildable)
	}
	if got, want := v.PHPChoices(buildable), []string{"8.5", "8.4", "8.3", "7.4", "7.3"}; !slices.Equal(got, want) {
		t.Errorf("choices = %v, want %v", got, want)
	}
}
