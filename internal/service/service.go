package service

import (
	"fmt"

	"wpdev/internal/output"
	"wpdev/internal/project"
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

	dir, err := project.Require(slug)
	if err != nil {
		return err
	}
	addon := project.AddonFor(service)

	if adding {
		if err := env.AddOn(dir, addon); err != nil {
			return err
		}
	} else {
		if err := env.RemoveAddOn(dir, addon); err != nil {
			return err
		}
	}
	if m, err := project.LoadMeta(dir); err == nil {
		m.SetService(service, adding)
		if err := project.SaveMeta(dir, *m); err != nil {
			output.Warn("could not save site metadata: %v", err)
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
