package ddev

import (
	"fmt"
	"os"
	"os/exec"
)

// Run executes a ddev subcommand in dir, streaming stdout/stderr live.
func Run(dir string, args ...string) error {
	if dir == "" {
		return fmt.Errorf("internal error: ddev.Run called with empty dir")
	}
	cmd := exec.Command("ddev", args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

// Output executes a ddev subcommand in dir and returns combined output.
func Output(dir string, args ...string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("internal error: ddev.Output called with empty dir")
	}
	cmd := exec.Command("ddev", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}
