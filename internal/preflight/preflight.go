package preflight

import (
	"fmt"
	"os/exec"
)

func CheckDDEV() error {
	if _, err := exec.LookPath("ddev"); err != nil {
		return fmt.Errorf("ddev not found on PATH — install: https://ddev.com/get-started")
	}
	return nil
}

func CheckSuitableEnv() error {
	if err := CheckDDEV(); err != nil {
		return err
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		return fmt.Errorf("Docker isn't running — start Docker/Colima/OrbStack first")
	}
	return nil
}
