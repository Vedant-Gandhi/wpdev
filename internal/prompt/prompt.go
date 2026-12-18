package prompt

import (
	"github.com/AlecAivazis/survey/v2"
)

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

func Confirm(question string) bool {
	return ConfirmDefault(question, false)
}

func ConfirmDefault(question string, def bool) bool {
	var ok bool
	prompt := &survey.Confirm{
		Message: question,
		Default: def,
	}
	survey.AskOne(prompt, &ok)
	return ok
}
