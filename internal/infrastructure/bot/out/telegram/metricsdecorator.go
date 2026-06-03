package telegram

import (
	"context"
	"fmt"

	botports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	botmetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/metrics"
)

type NotifierDecorator struct {
	next    botports.NotificationSender
	metrics *botmetrics.Metrics
}

func NewNotifierDecorator(next botports.NotificationSender, m *botmetrics.Metrics) *NotifierDecorator {
	return &NotifierDecorator{next: next, metrics: m}
}

func (d *NotifierDecorator) SendNotification(ctx context.Context, chatID domain.ChatID, text string) error {
	if err := d.next.SendNotification(ctx, chatID, text); err != nil {
		return fmt.Errorf("send notification: %w", err)
	}
	d.metrics.SentNotifications.Inc()
	return nil
}
