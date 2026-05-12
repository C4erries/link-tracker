package contracts_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

func TestTopicResolver(t *testing.T) {
	t.Parallel()

	t.Run("resolves configured topic", func(t *testing.T) {
		t.Parallel()

		resolver, err := contracts.NewTopicResolver(map[string]string{
			contracts.LinkUpdateEventType.String(): "link.updates",
		})
		require.NoError(t, err)

		topic, err := resolver.Resolve(contracts.LinkUpdateEventType)
		require.NoError(t, err)
		assert.Equal(t, "link.updates", topic)
	})

	t.Run("keeps configured mappings unchanged", func(t *testing.T) {
		t.Parallel()

		source := map[string]string{
			contracts.LinkUpdateEventType.String(): "link.updates",
			"another-event":                        "another.events",
		}

		resolver, err := contracts.NewTopicResolver(source)
		require.NoError(t, err)

		source[contracts.LinkUpdateEventType.String()] = "mutated.topic"
		source["another-event"] = "mutated.another"

		linkUpdateTopic, err := resolver.Resolve(contracts.LinkUpdateEventType)
		require.NoError(t, err)
		assert.Equal(t, "link.updates", linkUpdateTopic)

		anotherTopic, err := resolver.Resolve(contracts.EventType("another-event"))
		require.NoError(t, err)
		assert.Equal(t, "another.events", anotherTopic)
	})

	t.Run("returns error for unknown event type", func(t *testing.T) {
		t.Parallel()

		resolver, err := contracts.NewTopicResolver(map[string]string{
			contracts.LinkUpdateEventType.String(): "link.updates",
		})
		require.NoError(t, err)

		topic, err := resolver.Resolve(contracts.EventType("unknown-event"))

		require.ErrorIs(t, err, contracts.ErrTopicNotFound)
		assert.Empty(t, topic)
	})
}

func TestNewTopicResolverValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		topics    map[string]string
		wantError error
	}{
		{
			name:      "empty mapping",
			topics:    nil,
			wantError: contracts.ErrTopicResolverMappingEmpty,
		},
		{
			name: "unnormalized event type",
			topics: map[string]string{
				" link-update ": "link.updates",
			},
			wantError: contracts.ErrTopicResolverEventInvalid,
		},
		{
			name: "non kebab event type",
			topics: map[string]string{
				"LinkUpdate": "link.updates",
			},
			wantError: contracts.ErrTopicResolverEventInvalid,
		},
		{
			name: "unnormalized topic",
			topics: map[string]string{
				contracts.LinkUpdateEventType.String(): " link.updates ",
			},
			wantError: contracts.ErrTopicResolverTopicInvalid,
		},
		{
			name: "non dotted topic",
			topics: map[string]string{
				contracts.LinkUpdateEventType.String(): "link-updates",
			},
			wantError: contracts.ErrTopicResolverTopicInvalid,
		},
		{
			name: "missing known event type",
			topics: map[string]string{
				"unknown-event": "unknown.events",
			},
			wantError: contracts.ErrTopicResolverEventMissing,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resolver, err := contracts.NewTopicResolver(tt.topics)

			require.ErrorIs(t, err, tt.wantError)
			assert.Nil(t, resolver)
		})
	}
}

func TestKnownEventTypes(t *testing.T) {
	t.Parallel()

	eventTypes := contracts.KnownEventTypes()

	assert.Equal(t, []contracts.EventType{contracts.LinkUpdateEventType}, eventTypes)

	eventTypes[0] = contracts.EventType("mutated")

	assert.Equal(t, []contracts.EventType{contracts.LinkUpdateEventType}, contracts.KnownEventTypes())
}
