package service

import (
	"fmt"
	"os"
	"path/filepath"

	"wpdev/internal/output"
	"wpdev/internal/prompt"
	"wpdev/internal/validate"
)

// Environment is the narrow slice of dev-tooling operations this package
// actually needs — declared here, by the caller, per Go convention.
// service only ever adds/removes add-ons and restarts, so that's all it
// asks for, even though the concrete implementation (ddev.Env) can
// do much more.
type Environment interface {
	AddOn(dir, name string) error
	RemoveAddOn(dir, name string) error
	Restart(dir string) error
}

var validServices = []string{"redis", "elasticsearch"}

func addonName(service string) string {
	switch service {
	case "redis":
		return "ddev/ddev-redis"
	case "elasticsearch":
		return "ddev/ddev-elasticsearch"
	default:
		return ""
	}
}

func sitesRoot() string {
	if v := os.Getenv("WPDEV_SITES_ROOT"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "wpdev-sites")
}

func requireProject(slug string) (string, error) {
	dir := filepath.Join(sitesRoot(), slug)
	if _, err := os.Stat(filepath.Join(dir, ".ddev")); err != nil {
		return "", fmt.Errorf("no ddev project found for slug %q at %s", slug, dir)
	}
	return dir, nil
}

func printServiceUsage() {
	output.Usage(
		"Usage: wpdev service <add|remove> <slug> [--service redis|elasticsearch]",
		"",
		"Subcommands:",
		"  add <slug> [--service redis|elasticsearch]      add an add-on service (prompted if --service omitted)",
		"  remove <slug> [--service redis|elasticsearch]   remove an add-on service (prompted if --service omitted)",
	)
}

// Run dispatches `wpdev service <subcommand>`. env is supplied by the
// caller (main), which owns constructing the concrete implementation.
func Run(args []string, env Environment) error {
	if len(args) == 0 {
		printServiceUsage()
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "add":
		return toggle(rest, true, env)
	case "remove":
		return toggle(rest, false, env)
	default:
		printServiceUsage()
		fmt.Printf("\nUnrecognized subcommand: %s\n", sub)
		return nil
	}
}

func toggle(args []string, adding bool, env Environment) error {
	var slug, service string
	i := 0
	for i < len(args) {
		switch args[i] {
		case "--service":
			if i+1 >= len(args) {
				printServiceUsage()
				fmt.Printf("\n--service requires a value\n")
				return nil
			}
			i++
			service = args[i]
		default:
			slug = args[i]
		}
		i++
	}
	if slug == "" {
		printServiceUsage()
		return nil
	}
	if err := validate.Slug(slug); err != nil {
		return err
	}

	if service == "" {
		label := "Service"
		if !adding {
			label = "Service to remove"
		}
		var err error
		service, err = prompt.SelectOne(label, validServices)
		if err != nil {
			return err
		}
	}
	if err := validate.InList(service, validServices); err != nil {
		return err
	}

	dir, err := requireProject(slug)
	if err != nil {
		return err
	}
	addon := addonName(service)

	if adding {
		if err := env.AddOn(dir, addon); err != nil {
			return err
		}
	} else {
		if err := env.RemoveAddOn(dir, addon); err != nil {
			return err
		}
	}
	if err := env.Restart(dir); err != nil {
		return err
	}

	if adding {
		output.Success("%s added to %q", service, slug)
	} else {
		output.Success("%s removed from %q", service, slug)
	}
	return nil
}