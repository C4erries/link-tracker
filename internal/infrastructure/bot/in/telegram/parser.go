package telegram

import (
	"strings"
)

func IsCommand(messageText string) bool {
	str := strings.TrimSpace(messageText)

	words := strings.Fields(str)
	if len(words) == 0 {
		return false
	}

	command := words[0]

	return command != "" && command[0] == '/'
}

func Parse(messageText string, registry *CommandRegistry) CommandType {
	if registry == nil {
		return CommandTypeUnknown
	}

	if !IsCommand(messageText) {
		return CommandTypeUnknown
	}

	str := strings.TrimSpace(messageText)
	words := strings.Fields(str)
	command := words[0]

	return registry.Resolve(command[1:])
}
