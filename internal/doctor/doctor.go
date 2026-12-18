package doctor

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/validate"
)

// Environment is the narrow slice of dev-tooling operations this package
// actually needs — declared here, by the caller, per Go convention.
// doctor only ever reads status, so that's all it asks for, even though
// the concrete implementation (ddev.Env) can do much more.
type Environment interface {
	Status(dir string) (ddev.SiteStatus, error)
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

	dir, err := project.Require(slug)
	if err != nil {
		return err
	}

	return runChecks(dir, env)
}

func runChecks(dir string, env Environment) error {
	status, err := env.Status(dir)
	if err != nil {
		return err
	}
	if status.Status != "running" {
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

func checkReachability(siteURL string) {
	if siteURL == "" {
		output.Warn("no site URL reported by ddev")
		return
	}

	resp, err := siteClient(false).Get(siteURL)
	trusted := err == nil
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		// Try again without verification, to tell "cert not trusted"
		// apart from "site actually down".
		resp, err = siteClient(true).Get(siteURL)
	}
	if err != nil {
		output.Warn("not reachable at %s: %v", siteURL, err)
		return
	}
	defer resp.Body.Close()

	switch location := resp.Header.Get("Location"); {
	case resp.StatusCode >= 400:
		output.Warn("%s answered with %d", siteURL, resp.StatusCode)
	case resp.StatusCode >= 300:
		output.Warn("%s redirects to %s, away from the site's own address — check the URL stored in WordPress", siteURL, location)
	default:
		output.Success("reachable at %s (%d)", siteURL, resp.StatusCode)
	}

	if !strings.HasPrefix(siteURL, "https://") {
		return
	}
	if trusted {
		output.Success("HTTPS certificate trusted")
	} else {
		output.Warn("HTTPS certificate not trusted — run 'mkcert -install'")
	}
}

// siteClient follows redirects only while they stay on the same host and
// port. Following one elsewhere would report on a different server.
func siteClient(insecure bool) *http.Client {
	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Host != via[0].URL.Host || len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	if insecure {
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	}
	return client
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
