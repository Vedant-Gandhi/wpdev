package preflight

import (
	"fmt"
	"os/exec"
	"strings"
)

// CheckDDEV verifies ddev is installed and Docker is running.
func CheckDDEV() error {
	if _, err := exec.LookPath("ddev"); err != nil {
		return fmt.Errorf("ddev not found on PATH — install: https://ddev.com/get-started")
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		return fmt.Errorf("Docker isn't running — start Docker/Colima/OrbStack first")
	}
	return nil
}

// CheckLandoConflict warns (does not fail) if VIP's Lando proxy is running,
// since both it and ddev-router want host ports 80/443.
func CheckLandoConflict() {
	out, err := exec.Command("docker", "ps", "--format", "{{.Names}}").Output()
	if err != nil {
		return
	}
	if strings.Contains(string(out), "landoproxy") {
		fmt.Println("⚠ VIP/Lando proxy is running — run 'vip dev-env stop' first to avoid port conflicts")
	}
}
