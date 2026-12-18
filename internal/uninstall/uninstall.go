package uninstall

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/prompt"
)

type Environment interface {
	Delete(dir string) error
	Ready() error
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
		"  --purge   also delete every site under $WPDEV_SITES_ROOT (default ~/wpdev-sites)",
		"            and ~/.wpdev, including snapshots (your actual sites!)",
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

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("could not determine home directory: %w", err)
	}
	sitesDir := project.Root()
	wpdevDir := filepath.Join(home, ".wpdev")

	// Ask, and check that the sites can be deleted properly, before
	// removing anything.
	if purge {
		if err := env.Ready(); err != nil {
			return fmt.Errorf("can't purge sites, nothing was removed: %w", err)
		}
		fmt.Println("--purge will delete:")
		fmt.Printf("    %s  (all your sites and their DDEV projects)\n", sitesDir)
		fmt.Printf("    %s  (snapshots and cached version lists)\n", wpdevDir)
		if !prompt.Confirm("Are you sure?") {
			fmt.Println("aborted, nothing was removed")
			return nil
		}
	}

	removeBinary()
	removeManPage()

	if purge {
		if !purgeSites(sitesDir, env) {
			output.Warn("some sites could not be deleted, so %s was kept", wpdevDir)
		} else if err := os.RemoveAll(wpdevDir); err != nil {
			output.Warn("could not remove %s: %v", wpdevDir, err)
		} else {
			output.Success("removed %s", wpdevDir)
		}
	} else {
		fmt.Println()
		fmt.Printf("Site data left untouched at %s and %s\n", sitesDir, wpdevDir)
		fmt.Println("'wpdev uninstall --purge' removes those too.")
	}

	fmt.Println()
	output.Success("wpdev uninstalled")
	return nil
}

// purgeSites deletes every ddev project directly under sitesDir, then
// sitesDir itself if that emptied it. Anything else in there is left alone,
// since $WPDEV_SITES_ROOT may point at a directory holding other things. It
// reports whether every site was deleted.
func purgeSites(sitesDir string, env Environment) bool {
	entries, err := os.ReadDir(sitesDir)
	if os.IsNotExist(err) {
		return true
	}
	if err != nil {
		output.Warn("could not read %s: %v", sitesDir, err)
		return false
	}

	all := true
	for _, e := range entries {
		dir := filepath.Join(sitesDir, e.Name())
		if !e.IsDir() || !project.IsProject(dir) {
			continue
		}
		fmt.Printf("  stopping and deleting %s...\n", e.Name())
		if err := env.Delete(dir); err != nil {
			output.Warn("could not delete %s, keeping its files: %v", e.Name(), err)
			all = false
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			output.Warn("could not remove %s: %v", dir, err)
			all = false
		}
	}

	if err := os.Remove(sitesDir); err == nil {
		output.Success("removed %s", sitesDir)
	} else if all {
		output.Warn("kept %s, it holds files that aren't sites", sitesDir)
	}
	return all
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
