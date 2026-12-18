package ddev

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// Status queries dir's live status/config from ddev.
func (Env) Status(dir string) (SiteStatus, error) {
	out, err := output(dir, "describe", "-j")
	if err != nil {
		return SiteStatus{}, fmt.Errorf("could not read status from ddev: %w", err)
	}
	status, err := parseStatus([]byte(out))
	if err != nil {
		return SiteStatus{}, err
	}
	// `describe` doesn't report this one.
	status.XDebugEnabled = configXDebug(dir)
	return status, nil
}

var xdebugSetting = regexp.MustCompile(`(?m)^xdebug_enabled:[ \t]*(true|false)\b`)

// configXDebug reads xdebug_enabled from the project's config files, where
// config.*.yaml overrides config.yaml in name order, as ddev merges them.
func configXDebug(dir string) bool {
	overrides, _ := filepath.Glob(filepath.Join(dir, ".ddev", "config.*.y*ml"))
	sort.Strings(overrides)

	enabled := false
	for _, path := range append([]string{filepath.Join(dir, ".ddev", "config.yaml")}, overrides...) {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if m := xdebugSetting.FindSubmatch(data); m != nil {
			enabled = string(m[1]) == "true"
		}
	}
	return enabled
}

// parseStatus reads the output of `ddev describe -j`.
func parseStatus(data []byte) (SiteStatus, error) {
	var parsed struct {
		Raw struct {
			Status        string `json:"status"`
			PHPVersion    string `json:"php_version"`
			WebserverType string `json:"webserver_type"`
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
				Status       string `json:"status"`
				FullName     string `json:"full_name"`
				ExposedPorts string `json:"exposed_ports"`
				HTTPURL      string `json:"http_url"`
				HTTPSURL     string `json:"https_url"`
			} `json:"services"`
		} `json:"raw"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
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
		Status:     parsed.Raw.Status,
		PHPVersion: parsed.Raw.PHPVersion,
		Webserver:  parsed.Raw.WebserverType,
		PrimaryURL: parsed.Raw.PrimaryURL,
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
			url := svc.HTTPSURL
			if url == "" {
				url = svc.HTTPURL
			}
			status.Services[name] = ServiceStatus{
				Status:       svc.Status,
				Host:         svc.FullName,
				ExposedPorts: svc.ExposedPorts,
				URL:          url,
			}
		}
	}

	return status, nil
}
