package main

import (
	"fmt"
	"os"

	"wpdev/internal/cache"
	"wpdev/internal/completion"
	"wpdev/internal/doctor"
	"wpdev/internal/engine/ddev"
	"wpdev/internal/output"
	"wpdev/internal/preflight"
	"wpdev/internal/service"
	"wpdev/internal/site"
	"wpdev/internal/uninstall"
	"wpdev/internal/versions"
)

// command describes one top-level subcommand: its name, help text, and the
// handler to invoke. usage() and main()'s dispatch both read from the same
// list, so adding a command means adding one entry where it's built.
type command struct {
	name string
	desc string
	run  func(args []string) error
}

// usage prints the top-level help text, including the COMMANDS list built
// from commands — passed in rather than read from a package global, since
// commands itself depends on env and can only be built inside main().
func usage(commands []command) {
	fmt.Println("wpdev: A ddev-based WordPress dev environment manager")
	fmt.Println()
	fmt.Println("USAGE:")
	fmt.Println("  wpdev <command> [subcommand] [flags]")
	fmt.Println()
	fmt.Println("COMMANDS:")

	nameWidth := len("help")
	for _, c := range commands {
		if len(c.name) > nameWidth {
			nameWidth = len(c.name)
		}
	}
	for _, c := range commands {
		fmt.Printf("  %-*s  %s\n", nameWidth, c.name, c.desc)
	}
	fmt.Printf("  %-*s  %s\n", nameWidth, "help", "Show this help")

	fmt.Println()
	fmt.Println("Run any subcommand with no flags to enter interactive mode.")
	fmt.Println("See 'man wpdev' for full documentation.")
}

func main() {
	c := cache.NewFileCache(cache.DefaultDir())

	env := ddev.New(c)
	v := versions.NewVersions(c)

	if err := preflight.CheckSuitableEnv(); err != nil {
		fmt.Fprintln(os.Stderr, output.Error("%v", err))
		os.Exit(1)
	}
	preflight.CheckConflict()

	commands := []command{
		{"site", "Manage WordPress sites (create, list, start, stop, delete, ssh, exec, wp, login, db, media-proxy, clone, update, snapshot)",
			func(args []string) error { return site.Run(args, env, v) }},
		{"service", "Manage add-on services (redis, elasticsearch)",
			func(args []string) error { return service.Run(args, env) }},
		{"doctor", "Check a site's health (running, reachable, cert trust, services)",
			func(args []string) error { return doctor.Run(args, env) }},
		{"versions", "Show available PHP/WordPress/DB versions (list, clear-cache)",
			func(args []string) error { return v.Run(args, env) }},
		{"completion", "Generate a shell completion script (bash, zsh)", completion.Run},
		{"uninstall", "Uninstall wpdev (use --purge to also remove ~/wpdev-sites and ~/.wpdev)",
			func(args []string) error { return uninstall.Run(args, env) }},
	}

	if len(os.Args) < 2 {
		usage(commands)
		return
	}

	cmdName := os.Args[1]

	if cmdName == "help" || cmdName == "-h" || cmdName == "--help" {
		usage(commands)
		return
	}

	for _, c := range commands {
		if c.name == cmdName {
			if err := c.run(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, output.Error("%v", err))
				os.Exit(1)
			}
			return
		}
	}

	fmt.Fprintln(os.Stderr, output.Error("unknown command '%s' — run 'wpdev help'", cmdName))
	os.Exit(1)
}