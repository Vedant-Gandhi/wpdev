package versions

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	out, _ := exec.Command("ddev", "config", "--php-version=99.9").CombinedOutput()
	re := regexp.MustCompile(`\[([^\]]+)\]`)
	m := re.FindStringSubmatch(string(out))
	if m == nil {
		return nil, fmt.Errorf("could not determine supported PHP versions from ddev")
	}
	versions := strings.Fields(m[1])
	writeCache("php.txt", versions)
	return versions, nil
}

// WordPress hits WordPress.org's stable-check API for current stable releases.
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
	body, _ := io.ReadAll(resp.Body)

	var raw map[string]string
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("failed to parse WordPress version data: %w", err)
	}
	var versions []string
	for v, status := range raw {
		if status == "latest" {
			versions = append(versions, v)
		}
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("no stable WordPress versions found")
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
