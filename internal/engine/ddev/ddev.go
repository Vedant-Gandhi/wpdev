package ddev

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Env drives ddev projects. Each exported method builds the equivalent
// `ddev ...` command and runs it via the unexported run/output helpers
// below — there's no separate low-level package for this; ddev is
// the only thing that ever needs to shell out to ddev, so there's nothing
// to reuse by splitting it out.
type Env struct{}

// New returns a ddev-backed Env. Callers should accept this as whatever
// narrow interface they actually need, not as Env itself.
func New() Env {
	return Env{}
}

// run executes a ddev subcommand in dir, streaming stdout/stderr live.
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

// output executes a ddev subcommand in dir and returns combined output.
func output(dir string, args ...string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("internal error: ddev.output called with empty dir")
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

// WP and WPOutput deliberately do NOT prepend "--" the way Exec does.
// `ddev exec` needs "--" to separate ddev's own flags from the command
// to run; `ddev wp` instead forwards args straight through to the wp-cli
// binary inside the container, and wp-cli treats a leading "--" as an
// (invalid) attempted subcommand name, not an options terminator — so
// prepending it here breaks every call, not just ones with dash-prefixed
// values. Callers that need to shield a specific positional value (e.g.
// login's username, search-replace's old/new) should include their own
// "--" in args at the right position, same as they already do.
func (Env) WP(dir string, args []string) error {
	return run(dir, append([]string{"wp"}, args...)...)
}

func (Env) WPOutput(dir string, args []string) (string, error) {
	return output(dir, append([]string{"wp"}, args...)...)
}

func (Env) ImportDB(dir, src string) error {
	return run(dir, "import-db", "--src="+src)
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

func (Env) Describe(dir string) (string, error) {
	return output(dir, "describe", "-j")
}

// SupportedPHPVersions returns the PHP versions ddev's own ddev-webserver
// image actually ships, by reading ddev's own source of truth for that —
// NOT a general "what PHP versions exist" answer (that's
// versions.PHP(), sourced from endoflife.date, and it's deliberately
// unaware of ddev). Callers wanting a buildable list should intersect
// the two. A future non-ddev engine would implement this same method
// with its own equivalent knowledge, however it gets it.
func (Env) SupportedPHPVersions() ([]string, error) {
	if cached, ok := readEngineCache("ddev-php-supported.txt", 24*time.Hour); ok {
		return cached, nil
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://raw.githubusercontent.com/ddev/ddev/main/pkg/nodeps/php_values.go")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch PHP versions from ddev source: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read ddev source: %w", err)
	}

	versions, err := extractValidPHPVersions(body)
	if err != nil {
		return nil, err
	}

	writeEngineCache("ddev-php-supported.txt", versions)
	return versions, nil
}

// extractValidPHPVersions parses src as Go source and resolves the actual
// values of the map ddev's own comment marks as the contract to watch:
// "ValidPHPVersions should be updated whenever PHP versions are added or
// removed". Rather than pattern-matching every quoted "N.N"-shaped string
// anywhere in the file, this specifically finds that declaration, and
// resolves each of its keys (const identifiers like PHP83, not literals)
// back to their actual string values via the file's const block.
func extractValidPHPVersions(src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to parse ddev source as Go — format may have changed: %w", err)
	}

	// Pass 1: build identifier -> string value for every top-level const
	// (PHP56 -> "5.6", etc.) — ValidPHPVersions' map keys reference these
	// by name, not by literal.
	constValues := map[string]string{}
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				val, err := strconv.Unquote(lit.Value)
				if err != nil {
					continue
				}
				constValues[name.Name] = val
			}
		}
	}

	// Pass 2: find `var ValidPHPVersions = map[string]bool{...}` and
	// resolve each key through constValues.
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if name.Name != "ValidPHPVersions" || i >= len(vs.Values) {
					continue
				}
				comp, ok := vs.Values[i].(*ast.CompositeLit)
				if !ok {
					continue
				}
				var versions []string
				for _, elt := range comp.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					switch k := kv.Key.(type) {
					case *ast.Ident:
						if val, ok := constValues[k.Name]; ok {
							versions = append(versions, val)
						}
					case *ast.BasicLit:
						if k.Kind == token.STRING {
							if v, err := strconv.Unquote(k.Value); err == nil {
								versions = append(versions, v)
							}
						}
					}
				}
				if len(versions) == 0 {
					return nil, fmt.Errorf("found ValidPHPVersions but couldn't resolve any entries — ddev source format may have changed")
				}
				return versions, nil
			}
		}
	}

	return nil, fmt.Errorf("ValidPHPVersions declaration not found in ddev source — format may have changed")
}

// readEngineCache/writeEngineCache are ddev's own small file cache,
// deliberately not shared with internal/versions' cache — this package
// shouldn't need to know that package exists at all, same reasoning as
// not importing it elsewhere in here. A future engine package would have
// its own equivalent, or none at all if it doesn't need one.
func engineCacheDir() string {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".wpdev", "cache")
	os.MkdirAll(dir, 0o700)
	return dir
}

func readEngineCache(name string, maxAge time.Duration) ([]string, bool) {
	path := filepath.Join(engineCacheDir(), name)
	info, err := os.Stat(path)
	if err != nil || time.Since(info.ModTime()) > maxAge {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	return lines, len(lines) > 0
}

func writeEngineCache(name string, lines []string) {
	path := filepath.Join(engineCacheDir(), name)
	os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
}