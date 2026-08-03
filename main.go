package main

import (
	"fmt"
	"os"

	"wpdev/internal/completion"
	"wpdev/internal/output"
	"wpdev/internal/preflight"
	"wpdev/internal/service"
	"wpdev/internal/site"
	"wpdev/internal/uninstall"
	"wpdev/internal/versions"
)

// command describes one top-level subcommand: its name, help text, and the
// handler to invoke. usage() and main()'s dispatch both read from this
// single list, so adding a command means adding one entry here.
type command struct {
	name string
	desc string
	run  func(args []string) error
}

var commands = []command{
	{"site", "Manage WordPress sites (create, list, start, stop, delete, ssh, exec, wp, login, db)", site.Run},
	{"service", "Manage add-on services (redis, elasticsearch)", service.Run},
	{"versions", "Show available PHP/WordPress/DB versions (list, clear-cache)", versions.Run},
	{"completion", "Generate a shell completion script (bash, zsh)", completion.Run},
	{"uninstall", "Uninstall wpdev (use --purge to also remove everything including sites and cache data)", uninstall.Run},
}

func usage() {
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
	if err := preflight.CheckDDEV(); err != nil {
		fmt.Fprintln(os.Stderr, output.Error("%v", err))
		os.Exit(1)
	}
	preflight.CheckLandoConflict()

	if len(os.Args) < 2 {
		usage()
		return
	}

	cmdName := os.Args[1]

	if cmdName == "help" || cmdName == "-h" || cmdName == "--help" {
		usage()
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