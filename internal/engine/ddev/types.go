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

// ServiceStatus describes one of a project's containers, as ddev reports it.
type ServiceStatus struct {
	Status       string
	Host         string // hostname other containers can reach it on
	ExposedPorts string // comma-separated container ports
	URL          string // browser address, empty if it has none
}

// Address is where the service can be reached: its browser URL if it has
// one, otherwise host:port inside the project's network.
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
