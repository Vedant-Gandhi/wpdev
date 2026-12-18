package output

import "fmt"

const (
	colorReset  = "\033[0m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorRed    = "\033[31m"
)

func Success(format string, args ...interface{}) {
	fmt.Printf(colorGreen+"Success: "+format+colorReset+"\n", args...)
}

func Warn(format string, args ...interface{}) {
	fmt.Printf(colorYellow+"Warning: "+format+colorReset+"\n", args...)
}

func Error(format string, args ...interface{}) string {
	return fmt.Sprintf(colorRed+"Error: "+format+colorReset, args...)
}

func Usage(lines ...string) {
	for _, l := range lines {
		fmt.Println(l)
	}
}
