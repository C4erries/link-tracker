package kafkain_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	kafkain "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/kafka"
	kafkamocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/kafka/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

func TestProcessMessage(t *testing.T) {
	t.Parallel()

	dlqErr := errors.New("dlq unavailable")
	commitErr := errors.New("commit unavailable")
	processingErr := errors.New("processing failed")

	tests := []struct {
		name            string
		retryPolicy     kafkain.RetryPolicy
		mutateMessage   func(*kafka.Message)
		setupMocks      func(*kafka.Message, *kafkamocks.NotifyLinkUpdateUseCase, *kafkamocks.MessageCommitter, *kafkamocks.DLQPublisher)
		wantErr         error
		wantErrContains string
	}{
		{
			name: "valid message commits",
			setupMocks: func(
				msg *kafka.Message,
				usecase *kafkamocks.NotifyLinkUpdateUseCase,
				committer *kafkamocks.MessageCommitter,
				_ *kafkamocks.DLQPublisher,
			) {
				usecase.EXPECT().Handle(mock.Anything, expectedNotifyCommand()).Return(nil).Once()
				committer.EXPECT().CommitMessages(mock.Anything, *msg).Return(nil).Once()
			},
		},
		{
			name: "bad json publishes dlq and commits",
			mutateMessage: func(msg *kafka.Message) {
				msg.Value = []byte(`{`)
			},
			setupMocks: func(
				msg *kafka.Message,
				_ *kafkamocks.NotifyLinkUpdateUseCase,
				committer *kafkamocks.MessageCommitter,
				dlqPublisher *kafkamocks.DLQPublisher,
			) {
				dlqPublisher.EXPECT().
					Publish(mock.Anything, msg, errorIs(kafkain.ErrEventUnmarshalFailed)).
					Return(nil).
					Once()
				committer.EXPECT().CommitMessages(mock.Anything, *msg).Return(nil).Once()
			},
		},
		{
			name: "invalid event publishes dlq and commits",
			mutateMessage: func(msg *kafka.Message) {
				// empty description triggers ErrProcessedDescriptionRequired
				msg.Value = []byte(`{"linkId":42,"description":"","tgChatIds":[1001],"priority":"MEDIUM"}`)
			},
			setupMocks: func(
				msg *kafka.Message,
				_ *kafkamocks.NotifyLinkUpdateUseCase,
				committer *kafkamocks.MessageCommitter,
				dlqPublisher *kafkamocks.DLQPublisher,
			) {
				dlqPublisher.EXPECT().
					Publish(mock.Anything, msg, errorIs(kafkain.ErrEventValidationFailed)).
					Return(nil).
					Once()
				committer.EXPECT().CommitMessages(mock.Anything, *msg).Return(nil).Once()
			},
		},
		{
			name:        "usecase fails twice then succeeds commits without dlq",
			retryPolicy: fastRetryPolicy(2),
			setupMocks: func(
				msg *kafka.Message,
				usecase *kafkamocks.NotifyLinkUpdateUseCase,
				committer *kafkamocks.MessageCommitter,
				_ *kafkamocks.DLQPublisher,
			) {
				cmd := expectedNotifyCommand()
				usecase.EXPECT().Handle(mock.Anything, cmd).Return(errors.New("temporary failure 1")).Once()
				usecase.EXPECT().Handle(mock.Anything, cmd).Return(errors.New("temporary failure 2")).Once()
				usecase.EXPECT().Handle(mock.Anything, cmd).Return(nil).Once()
				committer.EXPECT().CommitMessages(mock.Anything, *msg).Return(nil).Once()
			},
		},
		{
			name:        "usecase always fails publishes dlq and commits",
			retryPolicy: fastRetryPolicy(2),
			setupMocks: func(
				msg *kafka.Message,
				usecase *kafkamocks.NotifyLinkUpdateUseCase,
				committer *kafkamocks.MessageCommitter,
				dlqPublisher *kafkamocks.DLQPublisher,
			) {
				usecase.EXPECT().Handle(mock.Anything, expectedNotifyCommand()).Return(processingErr).Times(3)
				dlqPublisher.EXPECT().
					Publish(mock.Anything, msg, errorIs(processingErr)).
					Return(nil).
					Once()
				committer.EXPECT().CommitMessages(mock.Anything, *msg).Return(nil).Once()
			},
		},
		{
			name: "dlq publish failed returns error without commit",
			mutateMessage: func(msg *kafka.Message) {
				msg.Value = []byte(`{`)
			},
			setupMocks: func(
				msg *kafka.Message,
				_ *kafkamocks.NotifyLinkUpdateUseCase,
				_ *kafkamocks.MessageCommitter,
				dlqPublisher *kafkamocks.DLQPublisher,
			) {
				dlqPublisher.EXPECT().
					Publish(mock.Anything, msg, errorIs(kafkain.ErrEventUnmarshalFailed)).
					Return(dlqErr).
					Once()
			},
			wantErr:         dlqErr,
			wantErrContains: "publish to dlq",
		},
		{
			name: "commit failed returns error",
			setupMocks: func(
				msg *kafka.Message,
				usecase *kafkamocks.NotifyLinkUpdateUseCase,
				committer *kafkamocks.MessageCommitter,
				_ *kafkamocks.DLQPublisher,
			) {
				usecase.EXPECT().Handle(mock.Anything, expectedNotifyCommand()).Return(nil).Once()
				committer.EXPECT().CommitMessages(mock.Anything, *msg).Return(commitErr).Once()
			},
			wantErr: commitErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msg := validProcessKafkaMessage()
			if tt.mutateMessage != nil {
				tt.mutateMessage(msg)
			}

			usecase := kafkamocks.NewNotifyLinkUpdateUseCase(t)
			committer := kafkamocks.NewMessageCommitter(t)
			dlqPublisher := kafkamocks.NewDLQPublisher(t)
			tt.setupMocks(msg, usecase, committer, dlqPublisher)

			consumer, err := kafkain.NewConsumerWithDependencies(
				discardLogger(),
				nil,
				committer,
				usecase,
				dlqPublisher,
				jsonEventDecoder{},
				tt.retryPolicy,
			)
			require.NoError(t, err)

			err = consumer.ProcessMessage(context.Background(), msg)

			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}

			require.Error(t, err)
			require.ErrorIs(t, err, tt.wantErr)

			if tt.wantErrContains != "" {
				assert.Contains(t, err.Error(), tt.wantErrContains)
			}
		})
	}
}

type jsonEventDecoder struct{}

func (jsonEventDecoder) Decode(_ context.Context, payload []byte) (contracts.ProcessedLinkUpdateEvent, error) {
	var event contracts.ProcessedLinkUpdateEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return contracts.ProcessedLinkUpdateEvent{}, err
	}

	return event, nil
}

func fastRetryPolicy(maxAttempts int) kafkain.RetryPolicy {
	return kafkain.RetryPolicy{
		MaxAttempts:    maxAttempts,
		InitialBackoff: time.Millisecond,
		MaxBackoff:     time.Millisecond,
	}
}

func validProcessKafkaMessage() *kafka.Message {
	return &kafka.Message{
		Topic:     "link.processed-updates",
		Partition: 1,
		Offset:    10,
		Key:       []byte("42"),
		Value: []byte(`{
			"linkId": 42,
			"description": "link changed",
			"tgChatIds": [1001, 1002],
			"priority": "MEDIUM"
		}`),
	}
}

func expectedNotifyCommand() command.NotifyLinkUpdateCommand {
	return command.NotifyLinkUpdateCommand{
		Message:  "link changed",
		Priority: "MEDIUM",
		ChatIDs: []domain.ChatID{
			domain.ChatID(1001),
			domain.ChatID(1002),
		},
	}
}

func errorIs(target error) interface{} {
	return mock.MatchedBy(func(err error) bool {
		return errors.Is(err, target)
	})
}
