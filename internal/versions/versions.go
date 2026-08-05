package versions

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"wpdev/internal/output"
)

func cacheDir() string {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".wpdev", "cache")
	os.MkdirAll(dir, 0o700)
	return dir
}

func readCache(name string, maxAge time.Duration) ([]string, bool) {
	path := filepath.Join(cacheDir(), name)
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

func writeCache(name string, lines []string) {
	path := filepath.Join(cacheDir(), name)
	os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
}

// PHP scrapes ddev's own validator error message for the supported PHP
// PHP returns the set of PHP versions that currently exist upstream,
// latest-first: the 3 most recent patch-less versions of the current
// major, plus the 2 most recent of the previous major (e.g.
// 8.5/8.4/8.3, 7.4/7.3). Sourced from endoflife.date — this is
// deliberately engine-agnostic: it answers "what PHP versions exist,"
// not "what can ddev build." Whether a given engine (ddev today,
// something else later) can actually build a given version is a
// separate question, answered by that engine's own
// SupportedPHPVersions() — see internal/engine/ddev for ddev's version
// of that. Callers wanting a buildable list should intersect this with
// the engine's supported set, not use this alone.
func PHP() ([]string, error) {
	if cached, ok := readCache("php.txt", 24*time.Hour); ok {
		return cached, nil
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://endoflife.date/api/v1/products/php/")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch PHP versions from endoflife.date: %w", err)
	}
	defer resp.Body.Close()

	var parsed struct {
		Result struct {
			Releases []struct {
				Name string `json:"name"`
			} `json:"releases"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("failed to parse endoflife.date response: %w", err)
	}
	if len(parsed.Result.Releases) == 0 {
		return nil, fmt.Errorf("no PHP versions found in endoflife.date response — format may have changed")
	}

	var versions []string
	for _, r := range parsed.Result.Releases {
		if r.Name != "" {
			versions = append(versions, r.Name)
		}
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("no usable PHP version entries in endoflife.date response — format may have changed")
	}

	// Latest first, overall.
	sort.Slice(versions, func(i, j int) bool {
		return versionLess(versions[j], versions[i])
	})

	// Show the 3 most recent versions of the current major, plus the 2
	// most recent versions of the previous major.
	versions = latestNPerMajor(versions, []int{3, 2})

	writeCache("php.txt", versions)
	return versions, nil
}

// latestNPerMajor walks a latest-first version list and takes counts[0]
// entries from the first (highest) major version encountered, counts[1]
// from the next distinct major, and so on. Assumes versions is already
// sorted latest-first.
func latestNPerMajor(versions []string, counts []int) []string {
	var result []string
	majorIdx := -1
	var currentMajor string
	takenInMajor := 0

	for _, v := range versions {
		major := strings.SplitN(v, ".", 2)[0]
		if major != currentMajor {
			majorIdx++
			currentMajor = major
			takenInMajor = 0
			if majorIdx >= len(counts) {
				break
			}
		}
		if takenInMajor < counts[majorIdx] {
			result = append(result, v)
			takenInMajor++
		}
	}
	return result
}

// WordPress returns the 6 most recent versions from WordPress.org's
// stable-check API, latest first.
func WordPress() ([]string, error) {
	if cached, ok := readCache("wp.txt", 24*time.Hour); ok {
		return cached, nil
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://api.wordpress.org/core/stable-check/1.0/")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch WordPress versions: %w", err)
	}
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)

	// Consume opening '{'
	if _, err := dec.Token(); err != nil {
		return nil, fmt.Errorf("failed to parse WordPress version data: %w", err)
	}

	var versions []string
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("failed to parse WordPress version data: %w", err)
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("unexpected token in WordPress version data")
		}

		var value string
		if err := dec.Decode(&value); err != nil {
			return nil, fmt.Errorf("failed to parse WordPress version data: %w", err)
		}

		versions = append(versions, key)
	}

	if len(versions) == 0 {
		return nil, fmt.Errorf("no WordPress versions found")
	}

	// The API's key ordering is oldest -> newest, so the newest 6 are the
	// last 6 keys. Reverse them so the returned slice is latest-first,
	// matching PHP() and what we want to display to the user.
	if len(versions) > 6 {
		versions = versions[len(versions)-6:]
	}
	for i, j := 0, len(versions)-1; i < j; i, j = i+1, j-1 {
		versions[i], versions[j] = versions[j], versions[i]
	}

	writeCache("wp.txt", versions)
	return versions, nil
}

func DB() []string {
	return []string{"mysql:8.0", "mysql:5.7", "mariadb:10.11", "mariadb:10.4"}
}

func Webserver() []string {
	return []string{"nginx-fpm", "apache-fpm"}
}

// ClearCache removes the cached php.txt/wp.txt files so the next call to
// PHP() or WordPress() re-fetches from the network.
func ClearCache() error {
	dir := cacheDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to read cache dir: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "php.txt" || name == "wp.txt" {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("failed to remove %s: %w", name, err)
			}
		}
	}
	return nil
}

// Run handles the `wpdev versions` command.
// Environment is the one thing this package needs from whatever engine
// is in use — declared here, by the caller, per Go convention. Without
// this, `wpdev versions list` would show every PHP version that exists
// upstream, including ones the active engine can't actually build.
type Environment interface {
	SupportedPHPVersions() ([]string, error)
}

func Run(args []string, env Environment) error {
	if len(args) == 0 {
		printVersionsUsage()
		return nil
	}

	switch args[0] {
	case "list":
		return list(args[1:], env)
	case "clear-cache":
		if err := ClearCache(); err != nil {
			return err
		}
		output.Success("versions cache cleared")
		return nil
	default:
		printVersionsUsage()
		fmt.Printf("\nUnrecognized subcommand: %s\n", args[0])
		return nil
	}
}

func printVersionsUsage() {
	output.Usage(
		"Usage: wpdev versions <list|clear-cache>",
		"",
		"Subcommands:",
		"  list [--json]  show available PHP/WordPress/DB/webserver options",
		"  clear-cache    wipe the cached PHP/WordPress version lists so the next 'list' re-fetches",
		"",
		"PHP versions shown are the intersection of what currently exists",
		"upstream and what the active engine can actually build.",
	)
}

// versionsJSON is list's --json shape.
type versionsJSON struct {
	PHP       []string `json:"php"`
	WordPress []string `json:"wordpress"`
	Database  []string `json:"database"`
	Webserver []string `json:"webserver"`
}

func list(args []string, env Environment) error {
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		}
	}

	php, err := buildablePHP(env)
	if err != nil {
		return err
	}
	wp, err := WordPress()
	if err != nil {
		return err
	}

	if asJSON {
		data, err := json.MarshalIndent(versionsJSON{
			PHP:       php,
			WordPress: wp,
			Database:  DB(),
			Webserver: Webserver(),
		}, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}

	fmt.Println("PHP:", strings.Join(php, ", "))
	fmt.Println("WordPress:", strings.Join(wp, ", "))
	fmt.Println("Database:", strings.Join(DB(), ", "))
	fmt.Println("Webserver:", strings.Join(Webserver(), ", "))
	return nil
}

// buildablePHP intersects PHP() (what exists upstream) with
// env.SupportedPHPVersions() (what the active engine can build) —
// mirrors internal/site's buildablePHPOptions, kept separate since that
// one lives in a different package with its own Environment interface;
// duplicating a ~10-line intersection is cheaper than introducing a
// shared dependency between the two for it.
func buildablePHP(env Environment) ([]string, error) {
	candidates, err := PHP()
	if err != nil {
		return nil, err
	}
	supported, err := env.SupportedPHPVersions()
	if err != nil {
		return nil, err
	}
	supportedSet := make(map[string]bool, len(supported))
	for _, v := range supported {
		supportedSet[v] = true
	}
	var result []string
	for _, v := range candidates {
		if supportedSet[v] {
			result = append(result, v)
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no PHP versions are both current upstream and supported by this environment — try 'wpdev versions clear-cache' if this seems wrong")
	}
	return result, nil
}

// versionLess compares two "MAJOR.MINOR"-style version strings numerically
// across an arbitrary number of dot-separated segments, e.g. "8.10" sorts
// after "8.9", and "6.4.3" compares correctly against "6.4".
func versionLess(a, b string) bool {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")

	for i := 0; i < len(pa) || i < len(pb); i++ {
		var av, bv int
		if i < len(pa) {
			av, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			bv, _ = strconv.Atoi(pb[i])
		}
		if av != bv {
			return av < bv
		}
	}
	return false
}