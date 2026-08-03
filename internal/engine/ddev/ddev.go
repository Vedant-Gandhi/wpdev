// Implement the ddev commands
package ddev

import (
	"fmt"
	"os"
	"os/exec"
)

type DdevEnv struct{}

// New returns a ddev-backed DdevEnv. Callers should accept this as whatever
// narrow interface they actually need, not as DdevEnv itself.
func New() DdevEnv {
	return DdevEnv{}
}

// run executes a ddev subcommand in dir, streaming stdout/stderr live.
func run(dir string, args ...string) error {
	if dir == "" {
		return fmt.Errorf("internal error: ddevengine.run called with empty dir")
	}
	cmd := exec.Command("ddev", args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

// output executes a ddev subcommand in dir and returns combined output.
func output(dir string, args ...string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("internal error: ddevengine.output called with empty dir")
	}
	cmd := exec.Command("ddev", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// ConfigureOptions is what's needed to set up a new project. Kept as a
// flat struct of the fields ddev's `config` command actually takes today,
// not a speculative general model.
type ConfigureOptions struct {
	ProjectName   string
	PHPVersion    string
	WebserverType string
	Database      string
	XDebugEnabled bool
}

func (DdevEnv) Configure(dir string, opts ConfigureOptions) error {
	return run(dir, "config",
		"--project-type=wordpress",
		"--project-name="+opts.ProjectName,
		"--php-version="+opts.PHPVersion,
		"--webserver-type="+opts.WebserverType,
		"--database="+opts.Database,
		fmt.Sprintf("--xdebug-enabled=%t", opts.XDebugEnabled),
	)
}

func (DdevEnv) Start(dir string) error   { return run(dir, "start") }
func (DdevEnv) Stop(dir string) error    { return run(dir, "stop") }
func (DdevEnv) Delete(dir string) error  { return run(dir, "delete", "-Oy") }
func (DdevEnv) Restart(dir string) error { return run(dir, "restart") }
func (DdevEnv) SSH(dir string) error     { return run(dir, "ssh") }

func (DdevEnv) Exec(dir string, args []string) error {
	return run(dir, append([]string{"exec", "--"}, args...)...)
}

func (DdevEnv) WP(dir string, args []string) error {
	return run(dir, append([]string{"wp", "--"}, args...)...)
}

func (DdevEnv) WPOutput(dir string, args []string) (string, error) {
	return output(dir, append([]string{"wp", "--"}, args...)...)
}

func (DdevEnv) ImportDB(dir, src string) error {
	return run(dir, "import-db", "--src="+src)
}

func (DdevEnv) ExportDB(dir, dest string) error {
	return run(dir, "export-db", "--file="+dest)
}

func (DdevEnv) AddOn(dir, name string) error {
	return run(dir, "add-on", "get", name)
}

func (DdevEnv) RemoveAddOn(dir, name string) error {
	return run(dir, "add-on", "remove", name)
}

func (DdevEnv) Describe(dir string) (string, error) {
	return output(dir, "describe", "-j")
}
