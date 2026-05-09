package di

import (
	"fmt"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
)

const (
	startCommandDescription   = "запустить бота"
	helpCommandDescription    = "показать список команд"
	trackCommandDescription   = "начать отслеживание ссылки"
	untrackCommandDescription = "прекратить отслеживание " +
		"ссылки"
	listCommandDescription   = "показать отслеживаемые ссылки"
	cancelCommandDescription = "отменить текущий процесс " +
		"отслеживания"
)

func newCommandRegistry(useCases botUseCases) (*telegram.CommandRegistry, error) {
	registry := telegram.NewCommandRegistry()

	startHandler, err := handlers.NewStartHandler(useCases.registerChat)
	if err != nil {
		return nil, fmt.Errorf("create start handler: %w", err)
	}

	trackHandler, err := handlers.NewTrackHandler(
		useCases.startTrack,
		useCases.ensureChatRegistered,
		useCases.provideTrackURL,
	)
	if err != nil {
		return nil, fmt.Errorf("create track handler: %w", err)
	}

	untrackHandler, err := handlers.NewUntrackHandler(useCases.untrack)
	if err != nil {
		return nil, fmt.Errorf("create untrack handler: %w", err)
	}

	listHandler, err := handlers.NewListHandler(useCases.listTrackedLinks)
	if err != nil {
		return nil, fmt.Errorf("create list handler: %w", err)
	}

	cancelHandler, err := handlers.NewCancelHandler(useCases.cancelTrack)
	if err != nil {
		return nil, fmt.Errorf("create cancel handler: %w", err)
	}

	helpHandler, err := handlers.NewHelpHandler(registry)
	if err != nil {
		return nil, fmt.Errorf("create help handler: %w", err)
	}

	unknownHandler, err := handlers.NewUnknownHandler(useCases.processTrackInput)
	if err != nil {
		return nil, fmt.Errorf("create unknown handler: %w", err)
	}

	if err = registerCommand(registry, telegram.CommandTypeStart, startCommandDescription, startHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeHelp, helpCommandDescription, helpHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeTrack, trackCommandDescription, trackHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeUntrack, untrackCommandDescription, untrackHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeList, listCommandDescription, listHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeCancel, cancelCommandDescription, cancelHandler); err != nil {
		return nil, err
	}

	if err = registry.SetUnknownHandler(unknownHandler); err != nil {
		return nil, fmt.Errorf("set unknown handler: %w", err)
	}

	return registry, nil
}

func registerCommand(
	registry *telegram.CommandRegistry,
	commandType telegram.CommandType,
	description string,
	handler telegram.Handler,
) error {
	if err := registry.Register(commandType, telegram.CommandSpec{Description: description}, handler); err != nil {
		return fmt.Errorf("register %s command: %w", commandType, err)
	}

	return nil
}
