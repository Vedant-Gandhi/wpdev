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

// The check runs at most once per process, and only when a command actually
// needs containers, so help, completion and the like work with Docker off.
var checkEnv = sync.OnceValue(preflight.CheckSuitableEnv)

// Ready reports whether ddev can be used right now. Call it before doing any
// work that would be wasted, or need undoing, if it can't.
func (Env) Ready() error { return checkEnv() }

// run streams stdout/stderr live.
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

// output returns stdout only, so stray stderr noise (e.g. Xdebug) never
// corrupts a caller that's parsing the result.
func output(dir string, args ...string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("internal error: ddev.output called with empty dir")
	}
	if err := checkEnv(); err != nil {
		return "", err
	}
	return capture(dir, args...)
}

// capture runs ddev without requiring Docker to be up.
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
