package site

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"wpdev/internal/output"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
)

// confirm asks before destructive steps; tests replace it.
var confirm = prompt.Confirm

// snapshotMeta is the small metadata file stored alongside each
// snapshot's db.sql.gz/uploads.tar.gz.
type snapshotMeta struct {
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
}

// snapshotsRoot is where slug's snapshots live. It isn't created here, so
// that listing or deleting never leaves empty directories behind.
func snapshotsRoot(slug string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".wpdev", "snapshots", slug)
}

// snapshotDir is the only way to turn a user-supplied name into a path, so
// every command that reads, writes or deletes a snapshot validates it.
func snapshotDir(slug, name string) (string, error) {
	if err := validateSnapshotName(name); err != nil {
		return "", err
	}
	return filepath.Join(snapshotsRoot(slug), name), nil
}

func printSnapshotUsage() {
	output.Usage(
		"Usage: wpdev site snapshot <create|list|restore|delete> <slug> ...",
		"",
		"Subcommands:",
		"  create <slug> [name]           snapshot the database + wp-content/uploads (name defaults to a timestamp)",
		"  list <slug>                    list snapshots for a site",
		"  restore <slug> <name>          overwrite the site's current DB + uploads with a snapshot",
		"  delete <slug> <name>           remove a snapshot",
		"",
		"Snapshots are stored under ~/.wpdev/snapshots/<slug>/<name>/, independent of the site itself.",
	)
}

func snapshotCmd(args []string, env Environment) error {
	if len(args) == 0 {
		printSnapshotUsage()
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "create":
		return snapshotCreate(rest, env)
	case "list":
		return snapshotList(rest)
	case "restore":
		return snapshotRestore(rest, env)
	case "delete":
		return snapshotDelete(rest)
	default:
		printSnapshotUsage()
		fmt.Printf("\nUnrecognized subcommand: %s\n", sub)
		return nil
	}
}

func snapshotCreate(args []string, env Environment) error {
	if len(args) < 1 {
		output.Usage("Usage: wpdev site snapshot create <slug> [name]")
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

	name := ""
	if len(args) > 1 {
		name = args[1]
	} else {
		name = time.Now().Format("20060102-150405")
	}
	snapDir, err := snapshotDir(slug, name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(snapDir); err == nil {
		return fmt.Errorf("snapshot %q already exists for %q — pick a different name or delete it first", name, slug)
	}
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		return err
	}

	fmt.Println("Exporting database...")
	dbPath := filepath.Join(snapDir, "db.sql.gz")
	if err := env.ExportDB(dir, dbPath); err != nil {
		os.RemoveAll(snapDir)
		return err
	}

	uploadsDir := filepath.Join(dir, "wp-content", "uploads")
	if _, err := os.Stat(uploadsDir); err == nil {
		fmt.Println("Archiving uploads...")
		if err := tarCreate(filepath.Join(snapDir, "uploads.tar.gz"), filepath.Join(dir, "wp-content"), "uploads"); err != nil {
			os.RemoveAll(snapDir)
			return fmt.Errorf("failed to archive uploads: %w", err)
		}
	}

	sm := snapshotMeta{Name: name, Slug: slug, CreatedAt: time.Now()}
	data, _ := json.MarshalIndent(sm, "", "  ")
	if err := os.WriteFile(filepath.Join(snapDir, "snapshot.json"), data, 0o644); err != nil {
		output.Warn("could not write snapshot metadata: %v", err)
	}

	output.Success("snapshot %q created for %q", name, slug)
	return nil
}

func snapshotList(args []string) error {
	if len(args) < 1 {
		output.Usage("Usage: wpdev site snapshot list <slug>")
		return nil
	}
	slug := args[0]
	if err := validate.Slug(slug); err != nil {
		return err
	}

	root := snapshotsRoot(slug)
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) == 0 {
		fmt.Printf("No snapshots for %q.\n", slug)
		return nil
	}

	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(root, name, "snapshot.json"))
		if err != nil {
			fmt.Printf("  %s\n", name)
			continue
		}
		var sm snapshotMeta
		if json.Unmarshal(data, &sm) == nil {
			fmt.Printf("  %s  (%s)\n", name, sm.CreatedAt.Format(time.RFC1123))
		} else {
			fmt.Printf("  %s\n", name)
		}
	}
	return nil
}

func snapshotRestore(args []string, env Environment) error {
	if len(args) < 2 {
		output.Usage("Usage: wpdev site snapshot restore <slug> <name>")
		return nil
	}
	slug, name := args[0], args[1]
	if err := validate.Slug(slug); err != nil {
		return err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return err
	}

	snapDir, err := snapshotDir(slug, name)
	if err != nil {
		return err
	}
	dbPath := filepath.Join(snapDir, "db.sql.gz")
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("no snapshot %q found for %q", name, slug)
	}

	if !confirm(fmt.Sprintf("This will overwrite %q's current database and uploads with snapshot %q. Continue?", slug, name)) {
		fmt.Println("aborted")
		return nil
	}

	// Unpack the uploads before touching anything, so a damaged archive
	// aborts the restore while the site is still intact.
	wpContent := filepath.Join(dir, "wp-content")
	staged := ""
	uploadsArchive := filepath.Join(snapDir, "uploads.tar.gz")
	if _, err := os.Stat(uploadsArchive); err == nil {
		if err := os.MkdirAll(wpContent, 0o755); err != nil {
			return err
		}
		staged, err = os.MkdirTemp(wpContent, ".wpdev-restore-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(staged)
		if err := tarExtract(uploadsArchive, staged); err != nil {
			return fmt.Errorf("failed to unpack uploads, nothing was changed: %w", err)
		}
	}

	fmt.Println("Restoring database...")
	if err := env.ImportDB(dir, dbPath); err != nil {
		return err
	}

	if staged != "" {
		fmt.Println("Restoring uploads...")
		if err := replaceDir(filepath.Join(staged, "uploads"), filepath.Join(wpContent, "uploads")); err != nil {
			return fmt.Errorf("failed to restore uploads: %w", err)
		}
	}

	output.Success("%q restored from snapshot %q", slug, name)
	return nil
}

// replaceDir moves src over dst, keeping dst's old contents until the move
// has succeeded.
func replaceDir(src, dst string) error {
	old := src + ".old"
	if err := os.Rename(dst, old); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		if restoreErr := os.Rename(old, dst); restoreErr != nil && !os.IsNotExist(restoreErr) {
			return fmt.Errorf("%w (previous contents could not be put back: %v)", err, restoreErr)
		}
		return err
	}
	return os.RemoveAll(old)
}

func snapshotDelete(args []string) error {
	if len(args) < 2 {
		output.Usage("Usage: wpdev site snapshot delete <slug> <name>")
		return nil
	}
	slug, name := args[0], args[1]
	if err := validate.Slug(slug); err != nil {
		return err
	}

	snapDir, err := snapshotDir(slug, name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(snapDir); err != nil {
		return fmt.Errorf("no snapshot %q found for %q", name, slug)
	}
	if err := os.RemoveAll(snapDir); err != nil {
		return err
	}

	output.Success("snapshot %q deleted for %q", name, slug)
	return nil
}

// validateSnapshotName requires a name to be a single path component, so it
// can never point outside the site's own snapshot directory, or at that
// directory itself.
func validateSnapshotName(name string) error {
	if name == "" || name == "." || name == ".." || name != filepath.Base(name) || strings.ContainsAny(name, "/\\\x00") {
		return fmt.Errorf("invalid snapshot name %q", name)
	}
	return nil
}

// tarCreate archives `subdir` (relative to baseDir) into destFile.
func tarCreate(destFile, baseDir, subdir string) error {
	cmd := exec.Command("tar", "-czf", destFile, "-C", baseDir, subdir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// tarExtract extracts srcFile into destDir (which must already exist).
func tarExtract(srcFile, destDir string) error {
	cmd := exec.Command("tar", "-xzf", srcFile, "-C", destDir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
