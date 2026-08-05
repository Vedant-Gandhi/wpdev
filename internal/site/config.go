package site

import (
	"encoding/json"
	"fmt"
)

// ddevConfig is a site's current PHP/DB/webserver/XDebug config, read
// live from ddev rather than cached — see the comment on meta for why.
type ddevConfig struct {
	PHP       string
	Database  string // "type:version", e.g. "mysql:8.0" — same shape versions.DB() and --database expect
	Webserver string
	XDebug    bool
}

// currentDdevConfig queries dir's live ddev config via Describe. ddev's
// exact JSON field names have shifted between versions before (notably
// around how database info is nested), so this tries a couple of known
// shapes rather than assuming one — and returns a clear error instead of
// silently guessing wrong if neither matches.
func currentDdevConfig(dir string, env Environment) (ddevConfig, error) {
	out, err := env.Describe(dir)
	if err != nil {
		return ddevConfig{}, fmt.Errorf("could not read current config from ddev (is the project running?): %w", err)
	}

	var parsed struct {
		Raw struct {
			PHPVersion     string `json:"php_version"`
			WebserverType  string `json:"webserver_type"`
			XDebugEnabled  bool   `json:"xdebug_enabled"`
			DatabaseType   string `json:"database_type"`
			DatabaseVer    string `json:"database_version"`
			DBInfo         struct {
				DatabaseType string `json:"database_type"`
				DatabaseVer  string `json:"database_version"`
			} `json:"dbinfo"`
		} `json:"raw"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		return ddevConfig{}, fmt.Errorf("could not parse ddev's config output: %w", err)
	}

	dbType := parsed.Raw.DatabaseType
	dbVer := parsed.Raw.DatabaseVer
	if dbType == "" {
		dbType = parsed.Raw.DBInfo.DatabaseType
	}
	if dbVer == "" {
		dbVer = parsed.Raw.DBInfo.DatabaseVer
	}

	cfg := ddevConfig{
		PHP:       parsed.Raw.PHPVersion,
		Webserver: parsed.Raw.WebserverType,
		XDebug:    parsed.Raw.XDebugEnabled,
	}
	if dbType != "" && dbVer != "" {
		cfg.Database = dbType + ":" + dbVer
	}

	if cfg.PHP == "" || cfg.Webserver == "" || cfg.Database == "" {
		return ddevConfig{}, fmt.Errorf("could not determine current PHP/database/webserver config from ddev's output — this may mean ddev's output format has changed; run 'ddev describe -j' directly to check")
	}
	return cfg, nil
}