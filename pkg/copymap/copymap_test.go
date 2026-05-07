package copymap_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	copymap "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/copymap"
)

func TestCopyMap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   map[string]int
	}{
		{
			name: "nil map",
			in:   nil,
		},
		{
			name: "non nil map",
			in: map[string]int{
				"a": 1,
				"b": 2,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := copymap.CopyMap(tt.in)
			assert.Equal(t, tt.in, got)

			if tt.in == nil {
				assert.Nil(t, got)
				return
			}

			got["new"] = 999
			_, exists := tt.in["new"]
			assert.False(t, exists)
		})
	}
}
