package ddev

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"

	"wpdev/internal/preflight"
)

// We only check for Docker when a command needs it, so help and completion work with it off.
var checkEnv = sync.OnceValue(preflight.CheckSuitableEnv)

func (Env) Ready() error { return checkEnv() }

func run(dir string, args ...string) error {
	if dir == "" {
		return fmt.Errorf("internal error: ddev.run called with empty dir")
	}
	if err := checkEnv(); err != nil {
		return err
	}
	cmd := exec.Command("ddev", args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

// Only stdout is returned, so warnings on stderr don't end up in what the caller is parsing.
func output(dir string, args ...string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("internal error: ddev.output called with empty dir")
	}
	if err := checkEnv(); err != nil {
		return "", err
	}
	return capture(dir, args...)
}

func capture(dir string, args ...string) (string, error) {
	cmd := exec.Command("ddev", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		if stderr.Len() > 0 {
			return stdout.String(), fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return stdout.String(), err
	}
	return stdout.String(), nil
}
