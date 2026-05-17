package summarizer_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/summarizer"
)

func TestTruncate(t *testing.T) {
	t.Run("text shorter than threshold returned unchanged", func(t *testing.T) {
		result := summarizer.Truncate("hello", 10)
		assert.Equal(t, "hello", result)
	})

	t.Run("text exactly at threshold returned unchanged", func(t *testing.T) {
		text := strings.Repeat("a", 10)
		result := summarizer.Truncate(text, 10)
		assert.Equal(t, text, result)
	})

	t.Run("text longer than threshold is truncated with ellipsis", func(t *testing.T) {
		result := summarizer.Truncate("hello world", 5)
		assert.Equal(t, "hello...", result)
	})

	t.Run("cyrillic: rune count not byte count", func(t *testing.T) {
		// "привет" = 6 runes but 12 bytes in UTF-8
		result := summarizer.Truncate("привет мир", 6)
		assert.Equal(t, "привет...", result)
	})

	t.Run("cyrillic: text exactly at threshold not truncated", func(t *testing.T) {
		text := strings.Repeat("я", 10)
		result := summarizer.Truncate(text, 10)
		assert.Equal(t, text, result)
	})

	t.Run("cyrillic: text longer than threshold truncated by runes", func(t *testing.T) {
		text := strings.Repeat("я", 15)
		result := summarizer.Truncate(text, 10)
		assert.Equal(t, strings.Repeat("я", 10)+"...", result)
	})

	t.Run("empty string with threshold 0 returned unchanged", func(t *testing.T) {
		result := summarizer.Truncate("", 0)
		assert.Empty(t, result)
	})

	t.Run("non-empty text with threshold 0 truncated to ellipsis", func(t *testing.T) {
		result := summarizer.Truncate("hi", 0)
		assert.Equal(t, "...", result)
	})

	t.Run("threshold 1 keeps first rune", func(t *testing.T) {
		result := summarizer.Truncate("hello", 1)
		assert.Equal(t, "h...", result)
	})

	t.Run("mixed ASCII and Cyrillic truncated by rune count", func(t *testing.T) {
		// "abяя" = 4 runes
		result := summarizer.Truncate("abяяяя", 4)
		assert.Equal(t, "abяя...", result)
	})
}
