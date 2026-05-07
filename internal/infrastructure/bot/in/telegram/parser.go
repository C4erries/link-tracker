package telegram

import (
	"strings"
)

func Parse(messageText string, registry *CommandRegistry) CommandType {
	if registry == nil {
		return CommandTypeUnknown
	}

	str := strings.TrimSpace(messageText)

	words := strings.Fields(str)
	if len(words) == 0 {
		return CommandTypeUnknown
	}

	command := words[0]
	if command == "" || command[0] != '/' {
		return CommandTypeUnknown
	}

	return registry.Resolve(command[1:])
}
