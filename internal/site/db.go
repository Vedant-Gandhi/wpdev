package site

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/validate"
)

func printDbUsage() {
	output.Usage(
		"Usage: wpdev site db <import|export> <slug> ...",
		"",
		"Subcommands:",
		"  import <slug> <path-or-url> [--search-replace old,new]",
		"  export <slug> [output-path] [--subsite <name-or-id>]",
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
		"Usage: wpdev site db export <slug> [output-path] [--subsite <name-or-id>]",
		"",
		"Defaults to <slug>-<timestamp>.sql.gz in the current directory if no output-path is given.",
		"",
		"Flags:",
		"  --subsite <name-or-id>   export only that subsite's tables, from a multisite network",
	)
}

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
		if err := checkSearchReplaceValues(searchFrom, searchTo); err != nil {
			return err
		}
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
		// ddev runs from the site folder, so relative paths need resolving first.
		localPath, err = filepath.Abs(source)
		if err != nil {
			return err
		}
		if _, err := os.Stat(localPath); err != nil {
			return fmt.Errorf("no file found at %s", localPath)
		}
	}

	fmt.Println("Importing database...")
	if err := env.ImportDB(dir, localPath); err != nil {
		return err
	}

	// An imported network still points at wherever it was exported from.
	if _, ok := project.ReadNetwork(dir); ok {
		if err := alignNetwork(env, dir); err != nil {
			return fmt.Errorf("database imported, but the network couldn't be moved to this site: %w", err)
		}
	}

	if searchReplace != "" {
		fmt.Println("Running search-replace...")
		if err := env.WP(dir, searchReplaceArgs(searchFrom, searchTo)); err != nil {
			return err
		}
	}

	output.Success("database imported into %q", slug)
	return nil
}

// Don't add a "--" separator here, because wp-cli would treat it as the text to search for.
func searchReplaceArgs(from, to string) []string {
	return []string{"search-replace", from, to, "--all-tables", "--precise"}
}

func checkSearchReplaceValues(values ...string) error {
	for _, v := range values {
		if strings.HasPrefix(v, "--") {
			return fmt.Errorf("can't search-replace %q: wp-cli reads values starting with \"--\" as flags", v)
		}
	}
	return nil
}

func dumpExtension(rawURL string) string {
	p := rawURL
	if u, err := url.Parse(rawURL); err == nil {
		p = u.Path
	}
	p = strings.ToLower(p)
	for _, ext := range []string{".sql.gz", ".tar.gz", ".tar.bz2", ".tar.xz"} {
		if strings.HasSuffix(p, ext) {
			return ext
		}
	}
	if ext := path.Ext(p); ext != "" {
		return ext
	}
	return ".sql"
}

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

	f, err := os.CreateTemp("", "wpdev-import-*"+dumpExtension(url))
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

func dbExport(args []string, env Environment) error {
	var slug, outPath, subsiteRef string
	for i := 0; i < len(args); i++ {
		var err error
		switch {
		case args[i] == "--subsite":
			if subsiteRef, i, err = nextArg(args, i); err != nil {
				return err
			}
		case strings.HasPrefix(args[i], "-"):
			printDbExportUsage()
			fmt.Printf("\nUnrecognized flag: %s\n", args[i])
			return nil
		case slug == "":
			slug = args[i]
		default:
			outPath = args[i]
		}
	}
	if slug == "" {
		printDbExportUsage()
		return nil
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	if subsiteRef != "" {
		return exportSubsite(env, slug, subsiteRef, outPath)
	}
	if outPath == "" {
		outPath = fmt.Sprintf("%s-%s.sql.gz", slug, time.Now().Format("20060102-150405"))
	}
	outPath, err = filepath.Abs(outPath)
	if err != nil {
		return err
	}

	fmt.Println("Exporting database...")
	if err := env.ExportDB(dir, outPath); err != nil {
		return err
	}

	output.Success("database exported to %s", outPath)
	return nil
}
