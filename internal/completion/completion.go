package completion

import (
	"embed"
	"fmt"
	"os"
)

//go:embed templates/wpdev.bash templates/wpdev.zsh
var completionFS embed.FS

// completionCmd handles `wpdev completion <bash|zsh>`, printing the
// requested shell's completion script to stdout so it can be sourced or
// installed, e.g.:
//
//	source <(wpdev completion bash)
//	source <(wpdev completion zsh)
func CompletionCmd(args []string) error {
	if len(args) == 0 {
		fmt.Println("usage: wpdev completion <bash|zsh>")
		return nil
	}

	var path string
	switch args[0] {
	case "bash":
		path = "completion/wpdev.bash"
	case "zsh":
		path = "completion/wpdev.zsh"
	default:
		return fmt.Errorf("unknown shell %q — supported: bash, zsh", args[0])
	}

	data, err := completionFS.ReadFile(path)
	if err != nil {
		return fmt.Errorf("could not read embedded completion script: %w", err)
	}
	_, err = os.Stdout.Write(data)
	return err
}
