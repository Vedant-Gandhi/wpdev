package ddev

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// run streams stdout/stderr live.
func run(dir string, args ...string) error {
	if dir == "" {
		return fmt.Errorf("internal error: ddev.run called with empty dir")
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