package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type RunnerDispatcher interface {
	Dispatch(ctx context.Context, im IncomingMessage) (OutgoingMessage, error)
}

type RunnerClient interface {
	GetUpdates(offset int) (tgbotapi.UpdatesChannel, error)
	SendMessage(om OutgoingMessage) error
	StopReceivingUpdates()
}

type Runner struct {
	logger     *slog.Logger
	client     RunnerClient
	dispatcher RunnerDispatcher
}

func NewRunner(logger *slog.Logger, client RunnerClient, dispatcher RunnerDispatcher) (*Runner, error) {
	if logger == nil {
		return nil, errors.New("logger is nil")
	}

	if client == nil {
		return nil, errors.New("client is nil")
	}

	if dispatcher == nil {
		return nil, errors.New("dispatcher is nil")
	}

	runner := &Runner{logger: logger, client: client, dispatcher: dispatcher}
	logger.Info(
		"runner creation success",
	)

	return runner, nil
}

func (r *Runner) Run(ctx context.Context) error {
	updates, err := r.client.GetUpdates(0)
	if err != nil {
		return fmt.Errorf("get updates: %w", err)
	}
	defer r.client.StopReceivingUpdates()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("runner stopped: %w", ctx.Err())
		case update, ok := <-updates:
			if !ok {
				r.logger.Info(
					"updates chan closed",
				)

				return nil
			}

			im, ok := MapUpdate(&update)
			if !ok {
				continue
			}

			r.logger.Debug(
				"message received",
				slog.Int("update_id", update.UpdateID),
				slog.Int("message_id", update.Message.MessageID),
			)

			out, dispatchErr := r.dispatcher.Dispatch(ctx, im)
			if dispatchErr != nil {
				r.logger.Error(
					"dispatch message error",
					slog.Int("update_id", update.UpdateID),
					slog.Int("message_id", update.Message.MessageID),
					slog.Int64("chat_id", im.ChatID),
					slog.String("error", dispatchErr.Error()),
				)

				continue
			}

			if err = r.client.SendMessage(out); err != nil {
				r.logger.Error(
					"send message error",
					slog.Int("update_id", update.UpdateID),
					slog.Int("message_id", update.Message.MessageID),
					slog.Int64("chat_id", im.ChatID),
					slog.String("error", err.Error()),
				)

				continue
			}
		}
	}
}
