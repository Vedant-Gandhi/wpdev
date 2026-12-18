package ddev

import (
	"encoding/json"
	"fmt"
)

func (Env) Configure(dir string, opts ConfigureOptions) error {
	return run(dir, "config",
		"--project-type=wordpress",
		"--project-name="+opts.ProjectName,
		"--php-version="+opts.PHPVersion,
		"--webserver-type="+opts.WebserverType,
		"--database="+opts.Database,
		fmt.Sprintf("--xdebug-enabled=%t", opts.XDebugEnabled),
	)
}

func (Env) Start(dir string) error   { return run(dir, "start") }
func (Env) Stop(dir string) error    { return run(dir, "stop") }
func (Env) Delete(dir string) error  { return run(dir, "delete", "-Oy") }
func (Env) Restart(dir string) error { return run(dir, "restart") }
func (Env) SSH(dir string) error     { return run(dir, "ssh") }

func (Env) Exec(dir string, args []string) error {
	return run(dir, append([]string{"exec", "--"}, args...)...)
}

// WP/WPOutput don't prepend "--": ddev forwards these straight to wp-cli,
// which treats a leading "--" as an invalid subcommand, not a terminator.
func (Env) WP(dir string, args []string) error {
	return run(dir, append([]string{"wp"}, args...)...)
}

func (Env) WPOutput(dir string, args []string) (string, error) {
	return output(dir, append([]string{"wp"}, args...)...)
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

// ProjectDir returns the directory of the ddev project called name, if ddev
// knows of one anywhere on this machine.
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
