package doctor

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
	"wpdev/internal/validate"
)

// Environment is the narrow slice of dev-tooling operations this package
// actually needs — declared here, by the caller, per Go convention.
// doctor only ever reads status, so that's all it asks for, even though
// the concrete implementation (ddev.Env) can do much more.
type Environment interface {
	Status(dir string) (ddev.SiteStatus, error)
}

func sitesRoot() string {
	if v := os.Getenv("WPDEV_SITES_ROOT"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "wpdev-sites")
}

func requireProject(slug string) (string, error) {
	dir := filepath.Join(sitesRoot(), slug)
	if _, err := os.Stat(filepath.Join(dir, ".ddev")); err != nil {
		return "", fmt.Errorf("no ddev project found for slug %q at %s", slug, dir)
	}
	return dir, nil
}

func printDoctorUsage() {
	output.Usage(
		"Usage: wpdev doctor <slug>",
		"",
		"Checks a site's health: whether it's running, reachable, has a",
		"trusted HTTPS certificate, and whether its services (database,",
		"redis, elasticsearch) and Mailpit are up.",
	)
}

// Run handles the `wpdev doctor <slug>` command.
func Run(args []string, env Environment) error {
	if len(args) == 0 {
		printDoctorUsage()
		return nil
	}
	slug := args[0]
	if err := validate.Slug(slug); err != nil {
		return err
	}

	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	return runChecks(dir, env)
}

func runChecks(dir string, env Environment) error {
	status, err := env.Status(dir)
	if err != nil || status.Status != "running" {
		output.Warn("site is not running")
		return nil
	}
	output.Success("site running")

	checkReachability(status.PrimaryURL)
	checkService(status, "db", "database")
	checkService(status, "redis", "redis")
	checkService(status, "elasticsearch", "elasticsearch")
	checkMailpit(status.MailpitURL)

	return nil
}

func checkReachability(url string) {
	if url == "" {
		output.Warn("no site URL reported by ddev")
		return
	}

	trustedClient := &http.Client{Timeout: 5 * time.Second}
	resp, err := trustedClient.Get(url)
	if err == nil {
		defer resp.Body.Close()
		output.Success("reachable at %s (%d)", url, resp.StatusCode)
		output.Success("HTTPS certificate trusted")
		return
	}

	// Trusted client failed — retry with verification off, to tell
	// "cert not trusted" apart from "site actually down".
	insecureClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp2, err2 := insecureClient.Get(url)
	if err2 != nil {
		output.Warn("not reachable at %s: %v", url, err)
		return
	}
	defer resp2.Body.Close()
	output.Success("reachable at %s (%d)", url, resp2.StatusCode)
	output.Warn("HTTPS certificate not trusted — run 'mkcert -install'")
}

func checkService(status ddev.SiteStatus, key, label string) {
	svc, ok := status.Services[key]
	if !ok {
		fmt.Printf("- %s not enabled\n", label)
		return
	}
	if svc.Status == "running" {
		output.Success("%s (%s)", label, svc.Status)
	} else {
		output.Warn("%s (%s)", label, svc.Status)
	}
}

func checkMailpit(url string) {
	if url == "" {
		fmt.Println("- mailpit not available")
		return
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err := client.Get(url)
	if err != nil {
		output.Warn("mailpit not reachable at %s: %v", url, err)
		return
	}
	defer resp.Body.Close()
	output.Success("mailpit reachable")
}