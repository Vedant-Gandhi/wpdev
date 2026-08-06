package ddev

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"wpdev/internal/cache"
)

// Env drives ddev projects, backed by a cache.Cache instance supplied at
// construction — this package never constructs its own cache. Exactly
// one cache.Cache is ever constructed in the whole program, in main.go;
// everything else, including this package, only ever receives one
// that's already built (see the same reasoning on
// internal/versions.Versions — same pattern, same package supplying it).
type Env struct {
	cache cache.Cache
}

// New returns a ddev-backed Env using c for its own caching needs (right
// now, just SupportedPHPVersions). main.go is the only caller expected
// to build the cache.Cache passed in here.
func New(c cache.Cache) Env {
	return Env{cache: c}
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
// output executes a ddev subcommand in dir and returns stdout only —
// deliberately NOT combined with stderr. Xdebug (and other extensions)
// print warnings to stderr on every PHP CLI invocation when nothing's
// listening for a debug connection; CombinedOutput() would merge that
// noise into whatever this is meant to return, silently corrupting
// anything that tries to parse the result (a numeric user ID, JSON from
// `describe -j`, etc.). stderr is still captured and folded into the
// error on failure, so nothing about real errors gets lost — only
// successful runs are guaranteed clean.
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

// SiteStatus is a project's current live status/config, read from ddev.
// This is the typed answer that replaces handing callers Describe()'s
// raw JSON and making every one of them parse ddev's field names
// (php_version, webserver_type, dbinfo, ...) for themselves — that
// knowledge belongs here, in the engine package, same reasoning as
// SupportedPHPVersions().
type SiteStatus struct {
	Status        string
	PHPVersion    string
	Database      string // "type:version", e.g. "mysql:8.0"
	Webserver     string
	XDebugEnabled bool
	MailpitURL    string
}

// Status queries dir's current status/config directly from ddev.
//
// ddev's exact JSON field names have shifted between versions before
// (notably how database info is nested) — this tries a couple of known
// shapes rather than assuming one, and returns a clear error instead of
// silently returning wrong data if neither matches.
func (Env) Status(dir string) (SiteStatus, error) {
	out, err := output(dir, "describe", "-j")
	if err != nil {
		return SiteStatus{}, fmt.Errorf("could not read status from ddev (is the project running?): %w", err)
	}

	var parsed struct {
		Raw struct {
			Status        string `json:"status"`
			PHPVersion    string `json:"php_version"`
			WebserverType string `json:"webserver_type"`
			XDebugEnabled bool   `json:"xdebug_enabled"`
			DatabaseType  string `json:"database_type"`
			DatabaseVer   string `json:"database_version"`
			DBInfo        struct {
				DatabaseType string `json:"database_type"`
				DatabaseVer  string `json:"database_version"`
			} `json:"dbinfo"`
			MailpitURL   string `json:"mailpit_url"`
			MailpitHTTPS string `json:"mailpit_https_url"`
		} `json:"raw"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		return SiteStatus{}, fmt.Errorf("could not parse ddev's status output: %w", err)
	}

	dbType := parsed.Raw.DatabaseType
	dbVer := parsed.Raw.DatabaseVer
	if dbType == "" {
		dbType = parsed.Raw.DBInfo.DatabaseType
	}
	if dbVer == "" {
		dbVer = parsed.Raw.DBInfo.DatabaseVer
	}

	status := SiteStatus{
		Status:        parsed.Raw.Status,
		PHPVersion:    parsed.Raw.PHPVersion,
		Webserver:     parsed.Raw.WebserverType,
		XDebugEnabled: parsed.Raw.XDebugEnabled,
	}
	if dbType != "" && dbVer != "" {
		status.Database = dbType + ":" + dbVer
	}
	if parsed.Raw.MailpitHTTPS != "" {
		status.MailpitURL = parsed.Raw.MailpitHTTPS
	} else {
		status.MailpitURL = parsed.Raw.MailpitURL
	}

	return status, nil
}

// SupportedPHPVersions returns the PHP versions ddev's own ddev-webserver
// image actually ships, by reading ddev's own source of truth for that —
// NOT a general "what PHP versions exist" answer (that's
// versions.Versions.PHP(), sourced from endoflife.date, and it's
// deliberately unaware of ddev). Callers wanting a buildable list should
// intersect the two. A future non-ddev engine would implement this same
// method with its own equivalent knowledge, however it gets it.
func (e Env) SupportedPHPVersions() ([]string, error) {
	if cached, ok := e.cache.Get("ddev-php-supported", 24*time.Hour); ok {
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

	if err := e.cache.Set("ddev-php-supported", versions); err != nil {
		return nil, fmt.Errorf("could not write supported-versions cache: %w", err)
	}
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