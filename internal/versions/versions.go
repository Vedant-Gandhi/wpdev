package versions

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"wpdev/internal/cache"
	"wpdev/internal/output"
)

type Versions struct {
	cache cache.Cache
}

func NewVersions(c cache.Cache) *Versions {
	return &Versions{cache: c}
}

func (v *Versions) PHP() ([]string, error) {
	if cached, ok := v.cache.Get("php-releases", 24*time.Hour); ok {
		return cached, nil
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://endoflife.date/api/v1/products/php/")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch PHP versions from endoflife.date: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch PHP versions from endoflife.date: %s", resp.Status)
	}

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

	sort.Slice(versions, func(i, j int) bool {
		return versionLess(versions[j], versions[i])
	})

	if err := v.cache.Set("php-releases", versions); err != nil {
		output.Warn("could not write versions cache: %v", err)
	}
	return versions, nil
}

// Takes counts[0] versions from the newest major, counts[1] from the next, and so on.
// The list has to be sorted latest first.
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

func (v *Versions) WordPress() ([]string, error) {
	if cached, ok := v.cache.Get("wp", 24*time.Hour); ok {
		return cached, nil
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://api.wordpress.org/core/stable-check/1.0/")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch WordPress versions: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch WordPress versions: %s", resp.Status)
	}

	dec := json.NewDecoder(resp.Body)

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

	// The API lists the oldest first, so the newest versions are at the end.
	if len(versions) > 6 {
		versions = versions[len(versions)-6:]
	}
	for i, j := 0, len(versions)-1; i < j; i, j = i+1, j-1 {
		versions[i], versions[j] = versions[j], versions[i]
	}

	if err := v.cache.Set("wp", versions); err != nil {
		output.Warn("could not write versions cache: %v", err)
	}
	return versions, nil
}

func (v *Versions) DB() []string {
	return []string{"mysql:8.0", "mysql:5.7", "mariadb:10.11", "mariadb:10.4"}
}

func (v *Versions) Webserver() []string {
	return []string{"nginx-fpm", "apache-fpm"}
}

func (v *Versions) ClearCache() error {
	if err := v.cache.Delete("php-releases"); err != nil {
		return err
	}
	if err := v.cache.Delete("wp"); err != nil {
		return err
	}
	return nil
}

type Environment interface {
	SupportedPHPVersions() ([]string, error)
}

func (v *Versions) Run(args []string, env Environment) error {
	if len(args) == 0 {
		printVersionsUsage()
		return nil
	}

	switch args[0] {
	case "list":
		return v.list(args[1:], env)
	case "clear-cache":
		if err := v.ClearCache(); err != nil {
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

type versionsJSON struct {
	PHP       []string `json:"php"`
	WordPress []string `json:"wordpress"`
	Database  []string `json:"database"`
	Webserver []string `json:"webserver"`
}

func (v *Versions) list(args []string, env Environment) error {
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		}
	}

	buildable, err := v.BuildablePHP(env)
	if err != nil {
		return err
	}
	php := v.PHPChoices(buildable)
	wp, err := v.WordPress()
	if err != nil {
		return err
	}

	if asJSON {
		data, err := json.MarshalIndent(versionsJSON{
			PHP:       php,
			WordPress: wp,
			Database:  v.DB(),
			Webserver: v.Webserver(),
		}, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}

	fmt.Println("PHP:", strings.Join(php, ", "))
	fmt.Println("WordPress:", strings.Join(wp, ", "))
	fmt.Println("Database:", strings.Join(v.DB(), ", "))
	fmt.Println("Webserver:", strings.Join(v.Webserver(), ", "))
	return nil
}

func (v *Versions) BuildablePHP(env Environment) ([]string, error) {
	candidates, err := v.PHP()
	if err != nil {
		return nil, err
	}
	supported, err := env.SupportedPHPVersions()
	if err != nil {
		return nil, err
	}
	result := intersect(candidates, supported)
	if len(result) == 0 {
		return nil, fmt.Errorf("no PHP versions are both current upstream and supported by this environment — try 'wpdev versions clear-cache' if this seems wrong")
	}
	return result, nil
}

// Narrow the list only after filtering, so versions ddev can't build don't take up places.
func (v *Versions) PHPChoices(buildable []string) []string {
	return latestNPerMajor(buildable, []int{3, 2})
}

func intersect(ordered, other []string) []string {
	in := make(map[string]bool, len(other))
	for _, o := range other {
		in[o] = true
	}
	var result []string
	for _, o := range ordered {
		if in[o] {
			result = append(result, o)
		}
	}
	return result
}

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
