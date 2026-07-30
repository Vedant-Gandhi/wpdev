package prompt

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// SelectOne shows a numbered menu and returns the chosen option.
func SelectOne(label string, options []string) (string, error) {
	if len(options) == 0 {
		return "", fmt.Errorf("no options available for: %s", label)
	}
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Printf("%s:\n", label)
		for i, opt := range options {
			fmt.Printf("  %d) %s\n", i+1, opt)
		}
		fmt.Print("Choose a number: ")
		line, _ := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		n, err := strconv.Atoi(line)
		if err == nil && n >= 1 && n <= len(options) {
			return options[n-1], nil
		}
		fmt.Println("invalid selection, try again")
	}
}

// Confirm asks a yes/no question, defaulting to No.
func Confirm(question string) bool {
	reader := bufio.NewReader(os.Stdin)
	fmt.Printf("%s [y/N] ", question)
	line, _ := reader.ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}
