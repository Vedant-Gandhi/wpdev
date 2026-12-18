package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const generated = `<?php
/**
 * #ddev-generated: Automatically generated WordPress settings file.
 * ddev manages this file and may delete or overwrite the file unless this comment is removed.
 * It is recommended that you leave this file alone.
 */
define( 'MULTISITE', true );
define( 'SUBDOMAIN_INSTALL', true );
define( 'DOMAIN_CURRENT_SITE', 'a.ddev.site' );
`

func TestKeepNetworkConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wp-config.php")
	if err := os.WriteFile(path, []byte(generated), 0o640); err != nil {
		t.Fatal(err)
	}
	if !ConfigAtRisk(dir) {
		t.Fatal("a network with ddev's marker is at risk")
	}
	changed, err := KeepNetworkConfig(dir)
	if err != nil || !changed {
		t.Fatalf("changed = %v, err = %v", changed, err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "#ddev-generated") || strings.Contains(string(data), "ddev manages") {
		t.Errorf("marker still there:\n%s", data)
	}
	if !strings.Contains(string(data), "define( 'DOMAIN_CURRENT_SITE', 'a.ddev.site' );") {
		t.Errorf("settings lost:\n%s", data)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v", info.Mode())
	}
	if changed, _ := KeepNetworkConfig(dir); changed || ConfigAtRisk(dir) {
		t.Error("the second run should find nothing to do")
	}
}

func TestKeepNetworkConfigLeavesSingleSitesAlone(t *testing.T) {
	dir := t.TempDir()
	single := strings.ReplaceAll(generated, "define( 'MULTISITE', true );", "")
	if err := os.WriteFile(filepath.Join(dir, "wp-config.php"), []byte(single), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := KeepNetworkConfig(dir); changed || err != nil {
		t.Errorf("changed = %v, err = %v", changed, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "wp-config.php")); string(data) != single {
		t.Error("a single site's wp-config.php must not change")
	}
}
