package telegram

import (
	"context"
	"fmt"
	"log/slog"
)

type Handler interface {
	Handle(ctx context.Context, im IncomingMessage) (OutgoingMessage, error)
}

type Dispatcher struct {
	registry      *CommandRegistry
	logger        *slog.Logger
	cancelHandler Handler
}

func NewDispatcher(logger *slog.Logger, registry *CommandRegistry) (*Dispatcher, error) {
	if logger == nil {
		return nil, ErrLoggerNil
	}

	if registry == nil {
		return nil, ErrCommandRegistryNil
	}

	if err := registry.Validate(); err != nil {
		return nil, fmt.Errorf("validate command registry: %w", err)
	}

	cancelHandler, _ := registry.GetHandler(CommandTypeCancel)

	dispatcher := &Dispatcher{
		registry:      registry,
		logger:        logger,
		cancelHandler: cancelHandler,
	}

	return dispatcher, nil
}

func (d *Dispatcher) Dispatch(ctx context.Context, im IncomingMessage) (OutgoingMessage, error) {
	commandType := Parse(im.Text, d.registry)

	d.logger.Debug(
		"incoming message",
		slog.Int64("chat_id", im.ChatID),
		slog.Int("update_id", im.UpdateID),
		slog.String("command_type", string(commandType)),
	)

	if IsCommand(im.Text) && commandType != CommandTypeCancel && d.cancelHandler != nil {
		if _, err := d.cancelHandler.Handle(ctx, im); err != nil {
			d.logger.Error(
				"cancel-before-command failed",
				slog.Int64("chat_id", im.ChatID),
				slog.String("command_type", string(commandType)),
				slog.String("error", err.Error()),
			)

			return OutgoingMessage{}, fmt.Errorf("cancel before command: %w", err)
		}
	}

	handler, ok := d.registry.GetHandler(commandType)
	if !ok {
		d.logger.Warn(
			"handler not found, fallback to unknown",
			slog.Int64("chat_id", im.ChatID),
			slog.String("command_type", string(commandType)),
		)

		handler, ok = d.registry.GetHandler(CommandTypeUnknown)
		if !ok {
			return OutgoingMessage{}, fmt.Errorf("%w: command_type: %s", ErrHandlerNotFound, commandType)
		}

		commandType = CommandTypeUnknown
	}

	out, err := handler.Handle(ctx, im)
	if err != nil {
		d.logger.Error(
			"handler failed",
			slog.Int64("chat_id", im.ChatID),
			slog.String("command_type", string(commandType)),
			slog.String("error", err.Error()),
		)

		return OutgoingMessage{}, fmt.Errorf("handle command: %w", err)
	}

	if im.ChatID != out.ChatID {
		d.logger.Warn(
			"incoming message chatID not equal outgoing chatID, fixing...",
			slog.Int64("incoming_id", im.ChatID),
			slog.Int64("outgoing_id", out.ChatID),
			slog.String("command_type", string(commandType)),
		)
		out.ChatID = im.ChatID
	}

	return out, nil
}
