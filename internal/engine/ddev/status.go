package ddev

import (
	"encoding/json"
	"fmt"
)

// Status queries dir's live status/config from ddev.
func (Env) Status(dir string) (SiteStatus, error) {
	out, err := output(dir, "describe", "-j")
	if err != nil {
		return SiteStatus{}, fmt.Errorf("could not read status from ddev (is the project running?): %w", err)
	}

	var parsed struct {
		Raw struct {
			Status        string `json:"status"`
			PHPVersion    string `json:"php_version"`
			WebserverType string `json:"webserver_type"`
			XDebugEnabled bool   `json:"xdebug_enabled"`
			DatabaseType  string `json:"database_type"`
			DatabaseVer   string `json:"database_version"`
			DBInfo        struct {
				DatabaseType string `json:"database_type"`
				DatabaseVer  string `json:"database_version"`
			} `json:"dbinfo"`
			PrimaryURL   string `json:"primary_url"`
			MailpitURL   string `json:"mailpit_url"`
			MailpitHTTPS string `json:"mailpit_https_url"`
			Services     map[string]struct {
				Status string `json:"status"`
			} `json:"services"`
		} `json:"raw"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		return SiteStatus{}, fmt.Errorf("could not parse ddev's status output: %w", err)
	}

	dbType := parsed.Raw.DatabaseType
	dbVer := parsed.Raw.DatabaseVer
	if dbType == "" {
		dbType = parsed.Raw.DBInfo.DatabaseType
	}
	if dbVer == "" {
		dbVer = parsed.Raw.DBInfo.DatabaseVer
	}

	status := SiteStatus{
		Status:        parsed.Raw.Status,
		PHPVersion:    parsed.Raw.PHPVersion,
		Webserver:     parsed.Raw.WebserverType,
		XDebugEnabled: parsed.Raw.XDebugEnabled,
		PrimaryURL:    parsed.Raw.PrimaryURL,
	}
	if dbType != "" && dbVer != "" {
		status.Database = dbType + ":" + dbVer
	}
	if parsed.Raw.MailpitHTTPS != "" {
		status.MailpitURL = parsed.Raw.MailpitHTTPS
	} else {
		status.MailpitURL = parsed.Raw.MailpitURL
	}

	if len(parsed.Raw.Services) > 0 {
		status.Services = make(map[string]ServiceStatus, len(parsed.Raw.Services))
		for name, svc := range parsed.Raw.Services {
			status.Services[name] = ServiceStatus{Status: svc.Status}
		}
	}

	return status, nil
}