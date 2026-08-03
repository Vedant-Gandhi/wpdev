package output

import "fmt"

const (
	colorReset  = "\033[0m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorRed    = "\033[31m"
)

// Success prints a green "Success: ..." line to stdout.
func Success(format string, args ...interface{}) {
	fmt.Printf(colorGreen+"Success: "+format+colorReset+"\n", args...)
}

// Warn prints a yellow "Warning: ..." line to stdout.
func Warn(format string, args ...interface{}) {
	fmt.Printf(colorYellow+"Warning: "+format+colorReset+"\n", args...)
}

// Error formats a red "Error: ..." line to stderr.
func Error(format string, args ...interface{}) string {
	return fmt.Sprintf(colorRed+"Error: "+format+colorReset, args...)
}

// Usage prints a multi-line command help block.
func Usage(lines ...string) {
	for _, l := range lines {
		fmt.Println(l)
	}
}