package ddev

import (
	"encoding/json"
	"fmt"
	"strings"
)

func (Env) Configure(dir string, opts ConfigureOptions) error {
	return run(dir, configArgs(opts)...)
}

func configArgs(opts ConfigureOptions) []string {
	args := []string{"config",
		"--project-type=wordpress",
		"--project-name=" + opts.ProjectName,
		"--php-version=" + opts.PHPVersion,
		"--webserver-type=" + opts.WebserverType,
		"--database=" + opts.Database,
		fmt.Sprintf("--xdebug-enabled=%t", opts.XDebugEnabled),
	}
	if len(opts.AdditionalHostnames) > 0 {
		args = append(args, "--additional-hostnames="+strings.Join(opts.AdditionalHostnames, ","))
	}
	return args
}

// Sync waits for file changes to reach both the host and the containers.
func (Env) Sync(dir string) error {
	_, err := output(dir, "mutagen", "sync")
	return err
}

func (Env) Start(dir string) error   { return run(dir, "start") }
func (Env) Stop(dir string) error    { return run(dir, "stop") }
func (Env) Delete(dir string) error  { return run(dir, "delete", "-Oy") }
func (Env) Restart(dir string) error { return run(dir, "restart") }
func (Env) SSH(dir string) error     { return run(dir, "ssh") }

func (Env) Exec(dir string, args []string) error {
	return run(dir, append([]string{"exec", "--"}, args...)...)
}

func (Env) WP(dir string, args []string) error {
	return run(dir, wpCommand(args)...)
}

func (Env) WPOutput(dir string, args []string) (string, error) {
	return output(dir, wpCommand(args)...)
}

// wp-cli ships with libraries that PHP 8.4 and later flag as deprecated, and
// Xdebug adds a stack trace to each of those. WordPress then turns them back on
// whenever WP_DEBUG is set, which ddev does by default. They bury the real output,
// so wp-cli runs without all three, while warnings and fatal errors still show.
const wpPHPArgs = "-d 'error_reporting=E_ALL & ~E_DEPRECATED & ~E_USER_DEPRECATED'"

// wpCommand runs wp-cli through ddev exec, which reads its argument as shell
// text, so the arguments are quoted to arrive exactly as given.
func wpCommand(args []string) []string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = shellQuote(a)
	}
	script := `env XDEBUG_MODE=off WP_DEBUG=false php ` + wpPHPArgs + ` "$(command -v wp)" ` + strings.Join(quoted, " ")
	return []string{"exec", "-q", script}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func (Env) ImportDB(dir, src string) error {
	return run(dir, "import-db", "--file="+src)
}

func (Env) ExportDB(dir, dest string) error {
	return run(dir, "export-db", "--file="+dest)
}

func (Env) AddOn(dir, name string) error {
	return run(dir, "add-on", "get", name)
}

func (Env) RemoveAddOn(dir, name string) error {
	return run(dir, "add-on", "remove", name)
}

func (Env) ProjectDir(name string) (string, bool, error) {
	out, err := output(".", "list", "-j")
	if err != nil {
		return "", false, fmt.Errorf("could not list ddev projects: %w", err)
	}
	return findProject([]byte(out), name)
}

func findProject(listJSON []byte, name string) (string, bool, error) {
	var parsed struct {
		Raw []struct {
			Name    string `json:"name"`
			AppRoot string `json:"approot"`
		} `json:"raw"`
	}
	if err := json.Unmarshal(listJSON, &parsed); err != nil {
		return "", false, fmt.Errorf("could not parse ddev's project list: %w", err)
	}
	for _, p := range parsed.Raw {
		if p.Name == name {
			return p.AppRoot, true, nil
		}
	}
	return "", false, nil
}
