package site

import (
	crand "crypto/rand"
	"fmt"
	"math/big"
	"os"
	"path/filepath"

	"wpdev/internal/output"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
)

func boolPtr(b bool) *bool { return &b }

// nextArg returns args[i+1] along with the advanced index, erroring instead
// of panicking if the flag at args[i] has no following value.
func nextArg(args []string, i int) (string, int, error) {
	if i+1 >= len(args) {
		return "", i, fmt.Errorf("flag %q requires a value", args[i])
	}
	return args[i+1], i + 1, nil
}

// resolveBool resolves a tri-state --flag/--no-flag pair against an
// explicit flag value, --yes (uses def), or an interactive prompt.
func resolveBool(flagVal *bool, label string, yes bool, def bool) bool {
	if flagVal != nil {
		return *flagVal
	}
	if yes {
		return def
	}
	return prompt.ConfirmDefault(label, def)
}

func resolve(current, label string, opts []string, yes bool, defaultVal string) (string, error) {
	if current != "" {
		if err := validate.InList(current, opts); err != nil {
			return "", err
		}
		return current, nil
	}
	if yes {
		return defaultVal, nil
	}
	return prompt.SelectOne(label, opts)
}

// requireFreeSlug errors if slug is taken, by a directory here or by a ddev
// project anywhere else. ddev identifies projects by name, so reusing one
// would make later commands act on the other project.
func requireFreeSlug(slug string, env Environment) error {
	dir := siteDir(slug)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("a site directory already exists at %s", dir)
	}
	other, found, err := env.ProjectDir(slug)
	if err != nil {
		return err
	}
	if found {
		return fmt.Errorf("ddev already has a project named %q at %s — pick another slug", slug, other)
	}
	return nil
}

// discardPartialSite removes a site that failed part-way through being made,
// so it doesn't block a retry. Only call it for a directory this run created.
func discardPartialSite(dir string, env Environment) {
	output.Warn("removing the unfinished site at %s", dir)
	if _, err := os.Stat(filepath.Join(dir, ".ddev", "config.yaml")); err == nil {
		if err := env.Delete(dir); err != nil {
			output.Warn("could not delete the ddev project, leaving %s in place: %v", dir, err)
			return
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		output.Warn("could not remove %s: %v", dir, err)
	}
}

func generatePassword(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[cryptoRandInt(len(charset))]
	}
	return string(b)
}

func cryptoRandInt(max int) int {
	n, err := crand.Int(crand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0
	}
	return int(n.Int64())
}
