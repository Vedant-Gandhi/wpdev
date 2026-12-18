package ddev

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"wpdev/internal/preflight"
)

// SupportedPHPVersions returns the PHP versions the installed ddev accepts,
// read from ddev's source at that release. Intersect with what exists
// upstream for a buildable list.
func (e Env) SupportedPHPVersions() ([]string, error) {
	if err := preflight.CheckDDEV(); err != nil {
		return nil, err
	}
	release, err := installedRelease()
	if err != nil {
		return nil, err
	}

	key := "ddev-php-supported-" + release
	if cached, ok := e.cache.Get(key, 24*time.Hour); ok {
		return cached, nil
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://raw.githubusercontent.com/ddev/ddev/" + release + "/pkg/nodeps/php_values.go")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch PHP versions from ddev source: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch PHP versions for ddev %s: %s", release, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read ddev source: %w", err)
	}

	versions, err := extractValidPHPVersions(body)
	if err != nil {
		return nil, err
	}

	if err := e.cache.Set(key, versions); err != nil {
		return nil, fmt.Errorf("could not write supported-versions cache: %w", err)
	}
	return versions, nil
}

// installedRelease is the release tag of the ddev on PATH.
func installedRelease() (string, error) {
	out, err := capture(".", "version", "-j")
	if err != nil {
		return "", fmt.Errorf("could not read ddev's version: %w", err)
	}
	return parseRelease([]byte(out))
}

var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+`)

// parseRelease reads `ddev version -j`. Development builds carry a suffix
// after the tag (v1.2.3-4-gabc123), which is dropped.
func parseRelease(data []byte) (string, error) {
	var parsed struct {
		Raw map[string]any `json:"raw"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", fmt.Errorf("could not parse ddev's version output: %w", err)
	}
	version, _ := parsed.Raw["DDEV version"].(string)
	tag := releaseTag.FindString(version)
	if tag == "" {
		return "", fmt.Errorf("unrecognized ddev version %q", version)
	}
	return tag, nil
}

// extractValidPHPVersions finds ddev's ValidPHPVersions map and resolves
// its keys (const identifiers) to their string values.
func extractValidPHPVersions(src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to parse ddev source as Go — format may have changed: %w", err)
	}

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
