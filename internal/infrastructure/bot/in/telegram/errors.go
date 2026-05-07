package telegram

import "errors"

var (
	ErrHandlerNotFound          = errors.New("handler not found")
	ErrHandlerNil               = errors.New("handler is nil")
	ErrLoggerNil                = errors.New("logger is nil")
	ErrCommandNotFound          = errors.New("command not found in commands map")
	ErrCommandRegistryNil       = errors.New("command registry is nil")
	ErrCommandRegistryEmpty     = errors.New("command registry is empty")
	ErrCommandTypeInvalid       = errors.New("command type is invalid")
	ErrCommandDescriptionEmpty  = errors.New("command description is empty")
	ErrCommandAlreadyRegistered = errors.New("command already registered")
	ErrUnknownHandlerNotSet     = errors.New("unknown handler is not set")
)
