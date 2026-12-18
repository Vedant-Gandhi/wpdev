// Package project knows where wpdev's sites live on disk and what wpdev
// records about each one. It's shared by every command that works on a site.
package project

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const metaFileName = ".wpdev-meta.json"

// Meta is what wpdev persists per site, so credentials can be shown again
// later. Live details (URLs, ports, running services) are read from the
// engine instead, never from here.
type Meta struct {
	Slug          string    `json:"slug"`
	Title         string    `json:"title"`
	AdminUser     string    `json:"admin_user"`
	AdminPassword string    `json:"admin_password"`
	AdminEmail    string    `json:"admin_email"`
	Elasticsearch bool      `json:"elasticsearch"`
	Redis         bool      `json:"redis"`
	PHPMyAdmin    bool      `json:"phpmyadmin"`
	XDebug        bool      `json:"xdebug"`
	MediaProxy    string    `json:"media_proxy,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// Root is the directory holding all sites: $WPDEV_SITES_ROOT, or
// ~/wpdev-sites. It is always absolute and is not created here.
func Root() string {
	root := os.Getenv("WPDEV_SITES_ROOT")
	if root == "" {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, "wpdev-sites")
	}
	if abs, err := filepath.Abs(root); err == nil {
		return abs
	}
	return root
}

// Dir is where the site named slug lives, whether or not it exists yet.
func Dir(slug string) string {
	return filepath.Join(Root(), slug)
}

// IsProject reports whether dir holds a ddev project.
func IsProject(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".ddev"))
	return err == nil
}

// Require returns slug's directory, erroring if there is no project there.
func Require(slug string) (string, error) {
	dir := Dir(slug)
	if !IsProject(dir) {
		return "", fmt.Errorf("no ddev project found for slug %q at %s", slug, dir)
	}
	return dir, nil
}

// SaveMeta writes m into the site directory. The file holds a password, so
// it is readable by its owner only.
func SaveMeta(dir string, m Meta) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, metaFileName), data, 0o600)
}

// LoadMeta reads the site's saved metadata.
func LoadMeta(dir string) (*Meta, error) {
	data, err := os.ReadFile(filepath.Join(dir, metaFileName))
	if err != nil {
		return nil, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
