package site

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wpdev/internal/output"
	"wpdev/internal/validate"
)

func printDbUsage() {
	output.Usage(
		"Usage: wpdev site db <import|export> <slug> ...",
		"",
		"Subcommands:",
		"  import <slug> <path-or-url> [--search-replace old,new]",
		"  export <slug> [output-path]",
	)
}

func printDbImportUsage() {
	output.Usage(
		"Usage: wpdev site db import <slug> <path-or-url> [--search-replace old,new]",
		"",
		"<path-or-url> can be a local file path or an http(s):// URL (downloaded automatically).",
		"",
		"Flags:",
		"  --search-replace <old,new>   run wp search-replace --all-tables --precise right after import",
		"                                (both sides required, comma-separated)",
		"",
		"Example:",
		"  wpdev site db import myblog ./backup.sql.gz --search-replace old.com,myblog.ddev.site",
	)
}

func printDbExportUsage() {
	output.Usage(
		"Usage: wpdev site db export <slug> [output-path]",
		"",
		"Defaults to <slug>-<timestamp>.sql.gz in the current directory if no output-path is given.",
	)
}

// dbCmd dispatches `wpdev site db <import|export>`.
func dbCmd(args []string, env Environment) error {
	if len(args) == 0 {
		printDbUsage()
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "import":
		return dbImport(rest, env)
	case "export":
		return dbExport(rest, env)
	default:
		printDbUsage()
		fmt.Printf("\nUnrecognized subcommand: %s\n", sub)
		return nil
	}
}

// dbImport imports a database dump into a site. The source can be a local
// file path or an http(s) URL — URLs are downloaded to a temp file first.
// If --search-replace old,new is given, a wp search-replace is run across
// all tables immediately after the import.
func dbImport(args []string, env Environment) error {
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
				printDbImportUsage()
				fmt.Printf("\nUnrecognized flag: %s\n", args[i])
				return nil
			}
		}
		i++
	}
	if slug == "" || source == "" {
		printDbImportUsage()
		return nil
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
	if err := env.ImportDB(dir, localPath); err != nil {
		return err
	}

	if searchReplace != "" {
		fmt.Println("Running search-replace...")
		// "--" stops wp-cli from parsing searchFrom/searchTo as flags if
		// either happens to start with a dash.
		if err := env.WP(dir, []string{"search-replace", "--all-tables", "--precise", "--", searchFrom, searchTo}); err != nil {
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
func dbExport(args []string, env Environment) error {
	if len(args) < 1 {
		printDbExportUsage()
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

	outPath := ""
	if len(args) > 1 {
		outPath = args[1]
	} else {
		outPath = fmt.Sprintf("%s-%s.sql.gz", slug, time.Now().Format("20060102-150405"))
	}

	fmt.Println("Exporting database...")
	if err := env.ExportDB(dir, outPath); err != nil {
		return err
	}

	output.Success("database exported to %s", outPath)
	return nil
}