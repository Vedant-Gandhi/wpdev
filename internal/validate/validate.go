package validate

import (
	"fmt"
	"regexp"
	"strings"
)

var slugRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// Slug validates a DNS/dir-safe project slug: lowercase alnum + hyphens,
// 1-63 chars, no leading/trailing hyphen, no path traversal characters.
func Slug(slug string) error {
	if !slugRe.MatchString(slug) {
		return fmt.Errorf("invalid slug %q — use lowercase letters, digits, hyphens only", slug)
	}
	if strings.Contains(slug, "..") || strings.Contains(slug, "/") {
		return fmt.Errorf("invalid slug %q — path traversal characters not allowed", slug)
	}
	return nil
}

// InList validates that value exists in the given allow-list.
func InList(value string, allowed []string) error {
	for _, v := range allowed {
		if value == v {
			return nil
		}
	}
	return fmt.Errorf("invalid value %q — allowed: %s", value, strings.Join(allowed, ", "))
}
