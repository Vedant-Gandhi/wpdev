package versions

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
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
// version list, so this list never drifts from what ddev actually supports.
func PHP() ([]string, error) {
	if cached, ok := readCache("php.txt", 24*time.Hour); ok {
		return cached, nil
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://raw.githubusercontent.com/ddev/ddev/main/pkg/nodeps/php_values.go")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch PHP versions from ddev source: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	// The version numbers are declared as named consts (PHP83 = "8.3") and
	// referenced by name inside ValidPHPVersions, not as literal strings in
	// the map itself — so just pull every quoted "X.Y" version string out of
	// the whole file and dedupe, rather than trying to isolate the map.
	verRe := regexp.MustCompile(`"(\d+\.\d+)"`)
	matches := verRe.FindAllStringSubmatch(string(body), -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no PHP versions parsed from ddev source — format may have changed")
	}

	seen := map[string]bool{}
	var versions []string
	for _, m := range matches {
		v := m[1]
		if !seen[v] {
			seen[v] = true
			versions = append(versions, v)
		}
	}
	sort.Slice(versions, func(i, j int) bool {
		return versionLess(versions[i], versions[j])
	})

	writeCache("php.txt", versions)
	return versions, nil
}

// WordPress returns the last 6 keys from WordPress.org's stable-check API.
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
	if len(versions) > 6 {
		versions = versions[len(versions)-6:]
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

// Run handles the `wpdev versions` command.
func Run(args []string) error {
	php, err := PHP()
	if err != nil {
		return err
	}
	wp, err := WordPress()
	if err != nil {
		return err
	}
	fmt.Println("PHP:", strings.Join(php, ", "))
	fmt.Println("WordPress:", strings.Join(wp, ", "))
	fmt.Println("Database:", strings.Join(DB(), ", "))
	fmt.Println("Webserver:", strings.Join(Webserver(), ", "))
	return nil
}

// versionLess compares two "MAJOR.MINOR" version strings numerically,
// e.g. "8.10" should sort after "8.9", not before it like a plain
// string comparison would put it.
func versionLess(a, b string) bool {
	pa := strings.SplitN(a, ".", 2)
	pb := strings.SplitN(b, ".", 2)

	amaj, _ := strconv.Atoi(pa[0])
	bmaj, _ := strconv.Atoi(pb[0])
	if amaj != bmaj {
		return amaj < bmaj
	}

	amin, _ := strconv.Atoi(pa[1])
	bmin, _ := strconv.Atoi(pb[1])
	return amin < bmin
}