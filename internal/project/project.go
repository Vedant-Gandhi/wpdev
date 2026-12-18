package project

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const metaFileName = ".wpdev-meta.json"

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

func Dir(slug string) string {
	return filepath.Join(Root(), slug)
}

func IsProject(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".ddev"))
	return err == nil
}

func Require(slug string) (string, error) {
	dir := Dir(slug)
	if !IsProject(dir) {
		return "", fmt.Errorf("no ddev project found for slug %q at %s", slug, dir)
	}
	return dir, nil
}

// The file holds the admin password, so only its owner can read it.
func SaveMeta(dir string, m Meta) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, metaFileName), data, 0o600)
}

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
