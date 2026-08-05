package preflight

import (
	"fmt"
	"os/exec"
	"strings"
)

// Verifies if suitable environment is properly running or not for the CLI to work.
func CheckSuitableEnv() error {
	if _, err := exec.LookPath("ddev"); err != nil {
		return fmt.Errorf("ddev not found on PATH — install: https://ddev.com/get-started")
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		return fmt.Errorf("Docker isn't running — start Docker/Colima/OrbStack first")
	}
	return nil
}

// Tries and check if any conflicting proxy is running.
func CheckConflict() error {
	out, err := exec.Command("docker", "ps", "--format", "{{.Names}}").Output()

	if err != nil {
		return fmt.Errorf("Failed to check if any conflicting environment is running or not")
	}
	if strings.Contains(string(out), "landoproxy") {
		return fmt.Errorf("Warning: VIP/Lando proxy is running.")
	}

	return nil
}
