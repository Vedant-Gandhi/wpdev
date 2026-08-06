package site

import (
	crand "crypto/rand"
	"fmt"
	"math/big"

	"wpdev/internal/prompt"
	"wpdev/internal/validate"
	"wpdev/internal/versions"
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

// buildablePHPOptions returns the PHP versions that both currently exist
// upstream (versions.PHP(), sourced from endoflife.date — engine-agnostic)
// and that env can actually build (env.SupportedPHPVersions() — ddev's
// own knowledge today, a different engine's own knowledge later). The
// intersection is what's safe to offer in a picker or validate a --php
// flag against; order follows versions.PHP()'s latest-first ordering.
func buildablePHPOptions(env Environment) ([]string, error) {
	candidates, err := versions.PHP()
	if err != nil {
		return nil, err
	}
	supported, err := env.SupportedPHPVersions()
	if err != nil {
		return nil, err
	}
	supportedSet := make(map[string]bool, len(supported))
	for _, v := range supported {
		supportedSet[v] = true
	}
	var result []string
	for _, v := range candidates {
		if supportedSet[v] {
			result = append(result, v)
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no PHP versions are both current upstream and supported by this environment — try 'wpdev versions clear-cache' if this seems wrong")
	}
	return result, nil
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