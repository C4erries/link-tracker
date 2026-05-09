//nolint:testpackage // Tests cover unexported SQL mapping helpers.
package outbox

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

type scanFunc func(dest ...any) error

func (fn scanFunc) Scan(dest ...any) error {
	return fn(dest...)
}

func TestScanReservedOutboxEvent(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	dedupKey := "dedup-42"
	partitionKey := "42"
	row := scanFunc(func(dest ...any) error {
		require.Len(t, dest, 7)

		*dest[0].(*uuid.UUID) = id
		*dest[1].(*string) = contracts.LinkUpdateEventType.String()
		*dest[2].(*[]byte) = []byte(`{"linkId":42}`)
		*dest[3].(*[]byte) = []byte(`{}`)
		*dest[4].(*int) = 3
		*dest[5].(**string) = &dedupKey
		*dest[6].(**string) = &partitionKey

		return nil
	})

	event, err := scanReservedOutboxEvent(row)

	require.NoError(t, err)
	assert.Equal(t, id, event.ID)
	assert.Equal(t, contracts.LinkUpdateEventType, event.EventType)
	assert.JSONEq(t, `{"linkId":42}`, string(event.Payload))
	assert.Equal(t, 3, event.Attempts)
	assert.Equal(t, &dedupKey, event.DedupKey)
	assert.Equal(t, &partitionKey, event.PartitionKey)
}
