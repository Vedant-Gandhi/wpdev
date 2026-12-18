package project

import (
	"os"
	"path/filepath"
	"regexp"
)

const (
	Subdomain    = "subdomain"
	Subdirectory = "subdirectory"
)

// NetworkTypes lists the supported kinds of multisite, default first.
var NetworkTypes = []string{Subdomain, Subdirectory}

// Network describes a site's multisite setup.
type Network struct {
	Type   string
	Domain string // includes the port when it isn't a default one
}

var (
	multisiteOn   = regexp.MustCompile(`(?mi)^\s*define\(\s*['"]MULTISITE['"]\s*,\s*true\s*\)`)
	subdomainOn   = regexp.MustCompile(`(?mi)^\s*define\(\s*['"]SUBDOMAIN_INSTALL['"]\s*,\s*true\s*\)`)
	networkDomain = regexp.MustCompile(`(?m)^\s*define\(\s*['"]DOMAIN_CURRENT_SITE['"]\s*,\s*['"]([^'"]*)['"]`)
)

// ReadNetwork reads wp-config.php, so it also sees networks set up by hand.
// It reports false for a single site.
func ReadNetwork(dir string) (Network, bool) {
	config, err := os.ReadFile(filepath.Join(dir, "wp-config.php"))
	if err != nil || !multisiteOn.Match(config) {
		return Network{}, false
	}
	n := Network{Type: Subdirectory}
	if subdomainOn.Match(config) {
		n.Type = Subdomain
	}
	if m := networkDomain.FindSubmatch(config); m != nil {
		n.Domain = string(m[1])
	}
	return n, true
}

var ddevMarker = regexp.MustCompile(`(?m)^.*#ddev-generated.*\n(?:.*ddev manages this file.*\n)?`)

// ConfigAtRisk reports whether ddev would overwrite a network's wp-config.php
// on its next start, which would throw the network settings away.
func ConfigAtRisk(dir string) bool {
	if _, ok := ReadNetwork(dir); !ok {
		return false
	}
	data, err := os.ReadFile(filepath.Join(dir, "wp-config.php"))
	return err == nil && ddevMarker.Match(data)
}

// KeepNetworkConfig removes the marker that lets ddev overwrite wp-config.php.
// It leaves single sites alone, and reports whether it changed anything.
func KeepNetworkConfig(dir string) (bool, error) {
	if !ConfigAtRisk(dir) {
		return false, nil
	}
	path := filepath.Join(dir, "wp-config.php")
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	note := []byte(" * wpdev removed ddev's marker here, so ddev leaves this file and its network settings alone.\n")
	return true, os.WriteFile(path, ddevMarker.ReplaceAll(data, note), info.Mode())
}
