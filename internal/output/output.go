package output

import "fmt"

const (
	colorReset  = "\033[0m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorRed    = "\033[31m"
)

// Prints a green colored success text.
func Success(format string, args ...interface{}) {
	fmt.Printf(colorGreen+"Success: "+format+colorReset+"\n", args...)
}

// Prints a yellow colored warning text.
func Warn(format string, args ...interface{}) {
	fmt.Printf(colorYellow+"Warning: "+format+colorReset+"\n", args...)
}

// Prints a red colored error text.
func Error(format string, args ...interface{}) string {
	return fmt.Sprintf(colorRed+"Error: "+format+colorReset, args...)
}
