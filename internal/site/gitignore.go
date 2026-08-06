package site

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Ignore entry
const wpdevGitignoreEntry = "wp-content/mu-plugins/wpdev-*.php"

// ensureMuPluginsGitignored appends an entry to dir/.gitignore covering wpdev's generated mu-plugins, if it's not already there.
func ensureMuPluginsGitignored(dir string) error {
	path := filepath.Join(dir, ".gitignore")

	existing := ""
	if data, err := os.ReadFile(path); err == nil {
		existing = string(data)
	}
	if strings.Contains(existing, wpdevGitignoreEntry) {
		return nil
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("could not update .gitignore: %w", err)
	}
	defer f.Close()

	prefix := "\n"
	if existing == "" || strings.HasSuffix(existing, "\n") {
		prefix = ""
	}
	if _, err := f.WriteString(prefix + "# added by wpdev — locally-generated mu-plugins, not site source\n" + wpdevGitignoreEntry + "\n"); err != nil {
		return fmt.Errorf("could not update .gitignore: %w", err)
	}
	return nil
}
