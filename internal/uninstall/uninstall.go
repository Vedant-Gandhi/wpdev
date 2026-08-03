// Package uninstall implements `wpdev uninstall`.
package uninstall

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"wpdev/internal/output"
	"wpdev/internal/prompt"
)

type Environment interface {
	Delete(dir string) error
}

const (
	binDest = "/usr/local/bin/wpdev"
	manDest = "/usr/local/share/man/man1/wpdev.1"
)

func printUninstallUsage() {
	output.Usage(
		"Usage: wpdev uninstall [--purge]",
		"",
		"Flags:",
		"  --purge   also delete ~/wpdev-sites and ~/.wpdev (your actual sites!)",
	)
}

// Run handles `wpdev uninstall [--purge]`. env is supplied by the caller
// (main), which owns constructing the concrete implementation.
func Run(args []string, env Environment) error {
	purge := false
	for _, a := range args {
		switch a {
		case "--purge":
			purge = true
		case "-h", "--help":
			printUninstallUsage()
			return nil
		default:
			printUninstallUsage()
			fmt.Printf("\nUnrecognized flag: %s\n", a)
			return nil
		}
	}

	if os.Geteuid() == 0 {
		return fmt.Errorf("don't run 'wpdev uninstall' as root — it will use sudo itself where needed")
	}

	removeBinary()
	removeManPage()

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("could not determine home directory: %w", err)
	}

	if purge {
		purgeSiteData(home, env)
	} else {
		fmt.Println()
		fmt.Println("Site data left untouched at ~/wpdev-sites and ~/.wpdev")
		fmt.Println("Run 'wpdev uninstall --purge' to remove those too.")
	}

	fmt.Println()
	output.Success("wpdev uninstalled")
	return nil
}

func removeBinary() {
	if _, err := os.Stat(binDest); err != nil {
		fmt.Printf("· %s not found, skipping\n", binDest)
		return
	}
	if err := sudoRun(true, "rm", "-f", binDest); err != nil {
		output.Warn("could not remove %s: %v", binDest, err)
		return
	}
	output.Success("removed %s", binDest)
}

func removeManPage() {
	if _, err := os.Stat(manDest); err != nil {
		fmt.Printf("· %s not found, skipping\n", manDest)
		return
	}
	if err := sudoRun(true, "rm", "-f", manDest); err != nil {
		output.Warn("could not remove %s: %v", manDest, err)
		return
	}
	// Best-effort, same as uninstall.sh's `|| true` chain — refreshing the
	// man-page index isn't worth failing the uninstall over.
	if err := sudoRun(false, "mandb"); err != nil {
		_ = sudoRun(false, "/usr/libexec/makewhatis", "/usr/local/share/man")
	}
	output.Success("removed %s", manDest)
}

func purgeSiteData(home string, env Environment) {
	sitesDir := filepath.Join(home, "wpdev-sites")
	wpdevDir := filepath.Join(home, ".wpdev")

	fmt.Println()
	fmt.Println("--purge will delete:")
	fmt.Printf("    %s  (all your sites and their DDEV projects)\n", sitesDir)
	fmt.Printf("    %s       (cached version lists)\n", wpdevDir)

	if !prompt.Confirm("Are you sure?") {
		fmt.Println("skipped purge")
		return
	}

	if entries, err := os.ReadDir(sitesDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(sitesDir, e.Name())
			if _, err := os.Stat(filepath.Join(dir, ".ddev")); err != nil {
				continue
			}
			fmt.Printf("  stopping and deleting %s...\n", e.Name())
			_ = env.Delete(dir) // best-effort, matches `|| true`
		}
		if err := os.RemoveAll(sitesDir); err != nil {
			output.Warn("could not remove %s: %v", sitesDir, err)
		} else {
			output.Success("removed %s", sitesDir)
		}
	}

	if err := os.RemoveAll(wpdevDir); err != nil {
		output.Warn("could not remove %s: %v", wpdevDir, err)
	} else {
		output.Success("removed %s", wpdevDir)
	}
}

// sudoRun shells out to `sudo <args...>`. When interactive is true,
// stdin/stdout/stderr are wired to the terminal so a sudo password prompt
// (and any output) is visible; when false, output is discarded, matching
// uninstall.sh's `&>/dev/null` on the mandb/makewhatis best-effort calls.
func sudoRun(interactive bool, args ...string) error {
	cmd := exec.Command("sudo", args...)
	if interactive {
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	} else {
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
	}
	return cmd.Run()
}