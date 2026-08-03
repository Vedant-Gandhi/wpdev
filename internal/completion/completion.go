package completion

import (
	"embed"
	"fmt"
	"os"

	"wpdev/internal/output"
)

//go:embed templates/wpdev.bash templates/wpdev.zsh
var templatesFS embed.FS

func printCompletionUsage() {
	output.Usage(
		"Usage: wpdev completion <bash|zsh>",
		"",
		"Prints a completion script to stdout — source or install it, e.g.:",
		"  source <(wpdev completion bash)",
		"  source <(wpdev completion zsh)",
	)
}

// Run handles `wpdev completion <bash|zsh>`, printing the requested
// shell's completion script to stdout so it can be sourced or installed,
// e.g.:
//
//	source <(wpdev completion bash)
//	source <(wpdev completion zsh)
func Run(args []string) error {
	if len(args) == 0 {
		printCompletionUsage()
		return nil
	}

	var path string
	switch args[0] {
	case "bash":
		path = "templates/wpdev.bash"
	case "zsh":
		path = "templates/wpdev.zsh"
	default:
		printCompletionUsage()
		fmt.Printf("\nUnrecognized shell: %s (supported: bash, zsh)\n", args[0])
		return nil
	}

	data, err := templatesFS.ReadFile(path)
	if err != nil {
		return fmt.Errorf("could not read embedded completion script: %w", err)
	}
	_, err = os.Stdout.Write(data)
	return err
}