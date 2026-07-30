package main

import (
	"fmt"
	"os"

	"wpdev/internal/preflight"
	"wpdev/internal/service"
	"wpdev/internal/site"
	"wpdev/internal/versions"
)

func usage() {
	fmt.Println(`wpdev — ddev-based WordPress dev environment manager

USAGE:
  wpdev <command> [subcommand] [flags]

COMMANDS:
  site      Manage WordPress sites (create, list, start, stop, delete, ssh, exec, wp)
  service   Manage add-on services (redis, elasticsearch)
  versions  Show available PHP/WordPress/DB versions
  help      Show this help

Run any subcommand with no flags to enter interactive mode.
See 'man wpdev' for full documentation.`)
}

func main() {
	if err := preflight.CheckDDEV(); err != nil {
		fmt.Fprintln(os.Stderr, "✗", err)
		os.Exit(1)
	}
	preflight.CheckLandoConflict()

	if len(os.Args) < 2 {
		usage()
		return
	}

	var err error
	switch os.Args[1] {
	case "site":
		err = site.Run(os.Args[2:])
	case "service":
		err = service.Run(os.Args[2:])
	case "versions":
		err = versions.Run(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command '%s' — run 'wpdev help'\n", os.Args[1])
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "✗", err)
		os.Exit(1)
	}
}
