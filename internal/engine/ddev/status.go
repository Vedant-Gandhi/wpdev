package ddev

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func (Env) Status(dir string) (SiteStatus, error) {
	out, err := output(dir, "describe", "-j")
	if err != nil {
		return SiteStatus{}, fmt.Errorf("could not read status from ddev: %w", err)
	}
	status, err := parseStatus([]byte(out))
	if err != nil {
		return SiteStatus{}, err
	}
	status.XDebugEnabled = configXDebug(dir)
	status.AdditionalHostnames = configList(dir, "additional_hostnames")
	return status, nil
}

var xdebugSetting = regexp.MustCompile(`(?m)^xdebug_enabled:[ \t]*(true|false)\b`)

// ddev's describe output leaves XDebug out, so we read it from the config files,
// where the later overrides win.
func configXDebug(dir string) bool {
	enabled := false
	for _, path := range configFiles(dir) {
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

// configFiles lists the project's config files in the order ddev applies them.
func configFiles(dir string) []string {
	overrides, _ := filepath.Glob(filepath.Join(dir, ".ddev", "config.*.y*ml"))
	sort.Strings(overrides)
	return append([]string{filepath.Join(dir, ".ddev", "config.yaml")}, overrides...)
}

var yamlListItem = regexp.MustCompile(`^\s+-\s*(.*?)\s*$`)

// configList reads a list setting such as additional_hostnames. A later file
// replaces the whole list from an earlier one, as ddev does.
func configList(dir, key string) []string {
	var list []string
	for _, path := range configFiles(dir) {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if found, ok := parseYAMLList(string(data), key); ok {
			list = found
		}
	}
	return list
}

func parseYAMLList(text, key string) ([]string, bool) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		rest, ok := strings.CutPrefix(line, key+":")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if inline, ok := strings.CutPrefix(rest, "["); ok {
			var list []string
			for _, item := range strings.Split(strings.TrimSuffix(inline, "]"), ",") {
				if item = unquote(item); item != "" {
					list = append(list, item)
				}
			}
			return list, true
		}
		var list []string
		for _, next := range lines[i+1:] {
			m := yamlListItem.FindStringSubmatch(next)
			if m == nil {
				break
			}
			list = append(list, unquote(m[1]))
		}
		return list, true
	}
	return nil, false
}

func unquote(s string) string {
	return strings.Trim(strings.TrimSpace(s), `'"`)
}
