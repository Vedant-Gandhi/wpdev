package ddev

import "wpdev/internal/cache"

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
	Status string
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
