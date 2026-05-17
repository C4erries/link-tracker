package summarizer

import (
	"context"
	"unicode/utf8"
)

func Truncate(text string, threshold int) string {
	if utf8.RuneCountInString(text) <= threshold {
		return text
	}
	return string([]rune(text)[:threshold]) + "..."
}

// TruncateSummarizer implements ports.Summarizer without any AI calls
type TruncateSummarizer struct{}

func (TruncateSummarizer) Summarize(_ context.Context, text string, threshold int) (string, error) {
	return Truncate(text, threshold), nil
}
