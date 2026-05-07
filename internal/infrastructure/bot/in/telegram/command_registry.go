package telegram

import "strings"

type CommandType string

const (
	CommandTypeUnknown CommandType = "unknown"
	CommandTypeStart   CommandType = "start"
	CommandTypeHelp    CommandType = "help"
	CommandTypeList    CommandType = "list"
	CommandTypeTrack   CommandType = "track"
	CommandTypeUntrack CommandType = "untrack"
	CommandTypeCancel  CommandType = "cancel"
)

type CommandSpec struct {
	Description string
}

type RegisteredCommand struct {
	Type CommandType
	Spec CommandSpec
}

type CommandRegistry struct {
	orderedTypes  []CommandType
	specByType    map[CommandType]CommandSpec
	typeByToken   map[string]CommandType
	handlerByType map[CommandType]Handler
}

func NewCommandRegistry() *CommandRegistry {
	return &CommandRegistry{
		orderedTypes:  make([]CommandType, 0),
		specByType:    make(map[CommandType]CommandSpec),
		typeByToken:   make(map[string]CommandType),
		handlerByType: make(map[CommandType]Handler),
	}
}

func (t CommandType) String() string {
	return string(t)
}

func (t CommandType) Sprint() string {
	return "/" + string(t)
}

func (r *CommandRegistry) Register(commandType CommandType, spec CommandSpec, handler Handler) error {
	if r == nil {
		return ErrCommandRegistryNil
	}

	if commandType == "" || commandType == CommandTypeUnknown {
		return ErrCommandTypeInvalid
	}

	if strings.TrimSpace(spec.Description) == "" {
		return ErrCommandDescriptionEmpty
	}

	if handler == nil {
		return ErrHandlerNil
	}

	if _, exists := r.specByType[commandType]; exists {
		return ErrCommandAlreadyRegistered
	}

	r.orderedTypes = append(r.orderedTypes, commandType)
	r.specByType[commandType] = spec
	r.typeByToken[commandType.String()] = commandType
	r.handlerByType[commandType] = handler

	return nil
}

func (r *CommandRegistry) SetUnknownHandler(handler Handler) error {
	if r == nil {
		return ErrCommandRegistryNil
	}

	if handler == nil {
		return ErrHandlerNil
	}

	r.handlerByType[CommandTypeUnknown] = handler

	return nil
}

func (r *CommandRegistry) Resolve(token string) CommandType {
	if r == nil {
		return CommandTypeUnknown
	}

	commandType, ok := r.typeByToken[token]
	if !ok {
		return CommandTypeUnknown
	}

	return commandType
}

func (r *CommandRegistry) GetCommandSpec(commandType CommandType) (CommandSpec, bool) {
	if r == nil {
		return CommandSpec{}, false
	}

	spec, ok := r.specByType[commandType]

	return spec, ok
}

func (r *CommandRegistry) GetRegisteredCommandTypes() []CommandType {
	if r == nil {
		return nil
	}

	copied := make([]CommandType, len(r.orderedTypes))
	copy(copied, r.orderedTypes)

	return copied
}

func (r *CommandRegistry) ListCommands() []RegisteredCommand {
	if r == nil {
		return nil
	}

	commands := make([]RegisteredCommand, 0, len(r.orderedTypes))
	for _, commandType := range r.orderedTypes {
		spec, ok := r.specByType[commandType]
		if !ok {
			continue
		}

		commands = append(commands, RegisteredCommand{
			Type: commandType,
			Spec: spec,
		})
	}

	return commands
}

func (r *CommandRegistry) GetHandler(commandType CommandType) (Handler, bool) {
	if r == nil {
		return nil, false
	}

	handler, ok := r.handlerByType[commandType]

	return handler, ok
}

func (r *CommandRegistry) Validate() error {
	if r == nil {
		return ErrCommandRegistryNil
	}

	if len(r.orderedTypes) == 0 {
		return ErrCommandRegistryEmpty
	}

	for _, commandType := range r.orderedTypes {
		if _, ok := r.specByType[commandType]; !ok {
			return ErrCommandNotFound
		}

		if _, ok := r.handlerByType[commandType]; !ok {
			return ErrHandlerNotFound
		}
	}

	if _, ok := r.handlerByType[CommandTypeUnknown]; !ok {
		return ErrUnknownHandlerNotSet
	}

	return nil
}
