package prompt

import (
	"github.com/AlecAivazis/survey/v2"
)

// SelectOne shows an arrow-key-navigable menu and returns the chosen option.
func SelectOne(label string, options []string) (string, error) {
	var choice string
	prompt := &survey.Select{
		Message: label + ":",
		Options: options,
	}
	if err := survey.AskOne(prompt, &choice); err != nil {
		return "", err
	}
	return choice, nil
}

// AskText prompts for free text input, returning defaultVal if the user
// just presses enter.
func AskText(label, defaultVal string) (string, error) {
	var answer string
	prompt := &survey.Input{
		Message: label + ":",
		Default: defaultVal,
	}
	if err := survey.AskOne(prompt, &answer); err != nil {
		return "", err
	}
	return answer, nil
}

// Confirm asks a yes/no question, defaulting to No.
func Confirm(question string) bool {
	return ConfirmDefault(question, false)
}

// ConfirmDefault asks a yes/no question with a caller-specified default,
// used so we can default some prompts to Yes (phpMyAdmin, XDebug) and
// others to No (Elasticsearch, Redis).
func ConfirmDefault(question string, def bool) bool {
	var ok bool
	prompt := &survey.Confirm{
		Message: question,
		Default: def,
	}
	survey.AskOne(prompt, &ok)
	return ok
}