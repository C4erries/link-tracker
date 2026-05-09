package di

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	telegramclient "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/clients/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

func newTelegramClient(cfg *config.Config, logger *slog.Logger) (*telegramclient.Client, error) {
	if cfg.Telegram.Enabled {
		client, err := telegramclient.NewClient(*cfg, logger)
		if err != nil {
			return nil, fmt.Errorf("create client: %w", err)
		}

		return client, nil
	}

	disabledCfg := *cfg
	if strings.TrimSpace(disabledCfg.Telegram.Token) == "" {
		disabledCfg.Telegram.Token = "disabled-token"
	}

	client, err := telegramclient.NewClientWithFactory(disabledCfg, logger, func(_ string) (telegramclient.BotAPI, error) {
		return newNoopTelegramAPI(), nil
	})
	if err != nil {
		return nil, fmt.Errorf("create noop telegram client: %w", err)
	}

	return client, nil
}

func setTelegramCommands(client *telegramclient.Client, registry *telegram.CommandRegistry) error {
	botCommands := make([]tgbotapi.BotCommand, 0, len(registry.ListCommands()))
	for _, registeredCommand := range registry.ListCommands() {
		botCommands = append(botCommands, tgbotapi.BotCommand{
			Command:     registeredCommand.Type.String(),
			Description: registeredCommand.Spec.Description,
		})
	}

	if err := client.SetMyCommands(botCommands); err != nil {
		return fmt.Errorf("set my commands: %w", err)
	}

	return nil
}

type noopTelegramAPI struct {
	updates chan tgbotapi.Update
	once    sync.Once
}

func newNoopTelegramAPI() *noopTelegramAPI {
	return &noopTelegramAPI{
		updates: make(chan tgbotapi.Update),
	}
}

func (a *noopTelegramAPI) GetUpdatesChan(_ tgbotapi.UpdateConfig) tgbotapi.UpdatesChannel {
	return tgbotapi.UpdatesChannel(a.updates)
}

func (a *noopTelegramAPI) Send(_ tgbotapi.Chattable) (tgbotapi.Message, error) {
	return tgbotapi.Message{}, nil
}

func (a *noopTelegramAPI) Request(_ tgbotapi.Chattable) (*tgbotapi.APIResponse, error) {
	return &tgbotapi.APIResponse{Ok: true}, nil
}

func (a *noopTelegramAPI) StopReceivingUpdates() {
	a.once.Do(func() {
		close(a.updates)
	})
}
