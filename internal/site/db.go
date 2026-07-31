package site

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wpdev/internal/ddev"
	"wpdev/internal/output"
	"wpdev/internal/validate"
)

// dbCmd dispatches `wpdev site db <import|export>`.
func dbCmd(args []string) error {
	if len(args) == 0 {
		fmt.Println("usage: wpdev site db <import|export> <slug> ...")
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "import":
		return dbImport(rest)
	case "export":
		return dbExport(rest)
	default:
		return fmt.Errorf("unknown db subcommand %q", sub)
	}
}

// dbImport imports a database dump into a site. The source can be a local
// file path or an http(s) URL — URLs are downloaded to a temp file first.
// If --search-replace old,new is given, a wp search-replace is run across
// all tables immediately after the import.
func dbImport(args []string) error {
	var slug, source, searchReplace string
	i := 0
	for i < len(args) {
		var err error
		switch args[i] {
		case "--search-replace":
			searchReplace, i, err = nextArg(args, i)
			if err != nil {
				return err
			}
		default:
			if !strings.HasPrefix(args[i], "-") {
				if slug == "" {
					slug = args[i]
				} else {
					source = args[i]
				}
			} else {
				return fmt.Errorf("unknown flag %q", args[i])
			}
		}
		i++
	}
	if slug == "" || source == "" {
		return fmt.Errorf("usage: wpdev site db import <slug> <path-or-url> [--search-replace old,new]")
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}

	var searchFrom, searchTo string
	if searchReplace != "" {
		parts := strings.SplitN(searchReplace, ",", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return fmt.Errorf("--search-replace requires both a search and a replace value, e.g. --search-replace old.example.com,new.example.com")
		}
		searchFrom, searchTo = parts[0], parts[1]
	}

	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	localPath := source
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		fmt.Println("Downloading database dump...")
		localPath, err = downloadToTemp(source)
		if err != nil {
			return fmt.Errorf("failed to download %s: %w", source, err)
		}
		defer os.Remove(localPath)
	} else {
		if _, err := os.Stat(localPath); err != nil {
			return fmt.Errorf("no file found at %s", localPath)
		}
	}

	fmt.Println("Importing database...")
	if err := ddev.Run(dir, "import-db", "--src="+localPath); err != nil {
		return err
	}

	if searchReplace != "" {
		fmt.Println("Running search-replace...")
		// "--" stops wp-cli from parsing searchFrom/searchTo as flags if
		// either happens to start with a dash.
		if err := ddev.Run(dir, "wp", "search-replace", "--all-tables", "--precise", "--", searchFrom, searchTo); err != nil {
			return err
		}
	}

	output.Success("database imported into %q", slug)
	return nil
}

// downloadToTemp fetches a URL to a temp file, preserving the source's
// extension (.sql, .sql.gz, .tar.gz, ...) so ddev can detect the format.
func downloadToTemp(url string) (string, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %s", resp.Status)
	}

	ext := filepath.Ext(url)
	if strings.Contains(url, ".sql.gz") {
		ext = ".sql.gz"
	} else if strings.Contains(url, ".tar.gz") {
		ext = ".tar.gz"
	}
	if ext == "" {
		ext = ".sql"
	}

	f, err := os.CreateTemp("", "wpdev-import-*"+ext)
	if err != nil {
		return "", err
	}
	defer f.Close()

	if _, err := io.Copy(f, resp.Body); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// dbExport exports a site's database to a local file. Defaults to
// <slug>-<timestamp>.sql.gz in the current directory if no path is given.
func dbExport(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: wpdev site db export <slug> [output-path]")
	}
	slug := args[0]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	outPath := ""
	if len(args) > 1 {
		outPath = args[1]
	} else {
		outPath = fmt.Sprintf("%s-%s.sql.gz", slug, time.Now().Format("20060102-150405"))
	}

	fmt.Println("Exporting database...")
	if err := ddev.Run(dir, "export-db", "--file="+outPath); err != nil {
		return err
	}

	output.Success("database exported to %s", outPath)
	return nil
}