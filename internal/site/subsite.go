package site

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"wpdev/internal/output"
	"wpdev/internal/project"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
)

func printSubsiteUsage() {
	output.Usage(
		"Usage: wpdev site subsite <add|list|remove> <slug> ...",
		"",
		"Subcommands:",
		"  add <slug> <name> [--title <text>]    add a subsite to a multisite network",
		"  list <slug>                           list the network's subsites",
		"  remove <slug> <name-or-id> [--force]  delete a subsite and its content",
		"",
		"A subsite's name is its subdomain, or its path on a subdirectory network.",
	)
}

type subsite struct {
	ID  int
	URL string
}

// name is how the subsite is addressed: its subdomain or its first path segment.
func (s subsite) name(netType string) string {
	u, err := url.Parse(s.URL)
	if err != nil {
		return ""
	}
	if netType == project.Subdirectory {
		return strings.Trim(u.Path, "/")
	}
	return strings.SplitN(u.Hostname(), ".", 2)[0]
}

var subsiteRow = regexp.MustCompile(`^(\d+),(https?://\S+)$`)

func listSubsites(env Environment, dir string) ([]subsite, error) {
	out, err := env.WPOutput(dir, []string{"site", "list", "--fields=blog_id,url", "--format=csv"})
	if err != nil {
		return nil, err
	}
	var sites []subsite
	for _, line := range strings.Split(out, "\n") {
		if m := subsiteRow.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			id, _ := strconv.Atoi(m[1])
			sites = append(sites, subsite{ID: id, URL: m[2]})
		}
	}
	return sites, nil
}

// findSubsite looks a subsite up by its name or its numeric ID.
func findSubsite(sites []subsite, netType, ref string) (subsite, error) {
	for _, s := range sites {
		if ref == strconv.Itoa(s.ID) || ref == s.name(netType) {
			return s, nil
		}
	}
	return subsite{}, fmt.Errorf("no subsite %q in this network, see: wpdev site subsite list", ref)
}

// runningNetwork finds slug's directory and checks that it's a network that
// wp-cli can reach.
func runningNetwork(slug string, env Environment) (string, project.Network, error) {
	if err := validate.Slug(slug); err != nil {
		return "", project.Network{}, err
	}
	dir, err := requireProject(slug)
	if err != nil {
		return "", project.Network{}, err
	}
	network, ok := project.ReadNetwork(dir)
	if !ok {
		return "", network, fmt.Errorf("%q isn't a multisite network — turn it into one with: wpdev site convert %s", slug, slug)
	}
	status, err := env.Status(dir)
	if err != nil {
		return "", network, err
	}
	if status.Status != "running" {
		return "", network, fmt.Errorf("%q is not running — start it with: wpdev site start %s", slug, slug)
	}
	return dir, network, nil
}

func subsiteCmd(args []string, env Environment) error {
	if len(args) == 0 {
		printSubsiteUsage()
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "add":
		return subsiteAdd(rest, env)
	case "list":
		return subsiteList(rest, env)
	case "remove":
		return subsiteRemove(rest, env)
	default:
		printSubsiteUsage()
		fmt.Printf("\nUnrecognized subcommand: %s\n", sub)
		return nil
	}
}

var subsiteName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

func subsiteAdd(args []string, env Environment) error {
	var slug, name, title string
	for i := 0; i < len(args); i++ {
		var err error
		switch {
		case args[i] == "--title":
			if title, i, err = nextArg(args, i); err != nil {
				return err
			}
		case strings.HasPrefix(args[i], "-"):
			printSubsiteUsage()
			fmt.Printf("\nUnrecognized flag: %s\n", args[i])
			return nil
		case slug == "":
			slug = args[i]
		default:
			name = args[i]
		}
	}
	if slug == "" || name == "" {
		printSubsiteUsage()
		return nil
	}
	if !subsiteName.MatchString(name) {
		return fmt.Errorf("invalid subsite name %q — use lowercase letters, digits and hyphens only", name)
	}
	dir, _, err := runningNetwork(slug, env)
	if err != nil {
		return err
	}
	if title == "" {
		title = name
	}
	return env.WP(dir, []string{"site", "create", "--slug=" + name, "--title=" + title})
}

func subsiteList(args []string, env Environment) error {
	if len(args) < 1 {
		printSubsiteUsage()
		return nil
	}
	dir, network, err := runningNetwork(args[0], env)
	if err != nil {
		return err
	}
	sites, err := listSubsites(env, dir)
	if err != nil {
		return err
	}
	for _, s := range sites {
		name := s.name(network.Type)
		if s.ID == 1 {
			name = "(main)"
		}
		fmt.Printf("%4d  %-20s %s\n", s.ID, name, s.URL)
	}
	return nil
}

func subsiteRemove(args []string, env Environment) error {
	var slug, ref string
	force := false
	for _, a := range args {
		switch {
		case a == "--force" || a == "-f":
			force = true
		case strings.HasPrefix(a, "-"):
			printSubsiteUsage()
			fmt.Printf("\nUnrecognized flag: %s\n", a)
			return nil
		case slug == "":
			slug = a
		default:
			ref = a
		}
	}
	if slug == "" || ref == "" {
		printSubsiteUsage()
		return nil
	}
	dir, network, err := runningNetwork(slug, env)
	if err != nil {
		return err
	}
	sites, err := listSubsites(env, dir)
	if err != nil {
		return err
	}
	target, err := findSubsite(sites, network.Type, ref)
	if err != nil {
		return err
	}
	if target.ID == 1 {
		return fmt.Errorf("that's the network's main site, delete the whole network with: wpdev site delete %s", slug)
	}
	if !force && !prompt.Confirm(fmt.Sprintf("This will permanently delete %s and its content. Continue?", target.URL)) {
		fmt.Println("aborted")
		return nil
	}
	return env.WP(dir, []string{"site", "delete", strconv.Itoa(target.ID), "--yes"})
}

var tableName = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// exportSubsite dumps only the tables of one site in a network. wp-cli writes
// the dump inside the project, and it is then compressed to outPath on the host.
func exportSubsite(env Environment, slug, ref, outPath string) error {
	dir, network, err := runningNetwork(slug, env)
	if err != nil {
		return err
	}
	sites, err := listSubsites(env, dir)
	if err != nil {
		return err
	}
	target, err := findSubsite(sites, network.Type, ref)
	if err != nil {
		return err
	}

	label := target.name(network.Type)
	if target.ID == 1 {
		label = "main"
	}
	if outPath == "" {
		outPath = fmt.Sprintf("%s-%s-%s.sql.gz", slug, label, time.Now().Format("20060102-150405"))
	}
	if outPath, err = filepath.Abs(outPath); err != nil {
		return err
	}

	out, err := env.WPOutput(dir, []string{"db", "tables", "--scope=blog", "--url=" + target.URL, "--format=csv"})
	if err != nil {
		return err
	}
	fields := strings.Fields(out)
	var tables []string
	if len(fields) > 0 {
		for _, t := range strings.Split(fields[len(fields)-1], ",") {
			if tableName.MatchString(t) {
				tables = append(tables, t)
			}
		}
	}
	if len(tables) == 0 {
		return fmt.Errorf("could not find any tables for %s", target.URL)
	}

	fmt.Printf("Exporting %s...\n", target.URL)
	tmp := fmt.Sprintf(".wpdev-export-%d.sql", time.Now().UnixNano())
	defer os.Remove(filepath.Join(dir, tmp))
	if err := env.WP(dir, []string{"db", "export", tmp, "--tables=" + strings.Join(tables, ",")}); err != nil {
		return err
	}
	if err := env.Sync(dir); err != nil {
		return err
	}
	if err := copyDump(filepath.Join(dir, tmp), outPath); err != nil {
		return err
	}

	output.Success("%s exported to %s", target.URL, outPath)
	fmt.Println("To load it back into a network without wiping the other sites, run from the site folder:")
	fmt.Printf("  ddev import-db --no-drop --file=%s\n", outPath)
	return nil
}

// copyDump writes src to dst, compressed if dst ends in .gz.
func copyDump(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if !strings.HasSuffix(dst, ".gz") {
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	}
	gz := gzip.NewWriter(out)
	if _, err := io.Copy(gz, in); err != nil {
		out.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
