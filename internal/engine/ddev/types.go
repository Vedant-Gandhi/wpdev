package ddev

import (
	"strings"

	"wpdev/internal/cache"
)

type Env struct {
	cache cache.Cache
}

type ConfigureOptions struct {
	ProjectName   string
	PHPVersion    string
	WebserverType string
	Database      string
	XDebugEnabled bool
}

type ServiceStatus struct {
	Status       string
	Host         string
	ExposedPorts string
	URL          string
}

func (s ServiceStatus) Address() string {
	if s.URL != "" {
		return s.URL
	}
	if s.ExposedPorts == "" {
		return s.Host
	}
	port, _, _ := strings.Cut(s.ExposedPorts, ",")
	return s.Host + ":" + port
}

type SiteStatus struct {
	Status        string
	PHPVersion    string
	Database      string // "type:version", e.g. "mysql:8.0"
	Webserver     string
	XDebugEnabled bool
	PrimaryURL    string
	MailpitURL    string
	Services      map[string]ServiceStatus
}

func New(c cache.Cache) Env {
	return Env{cache: c}
}
