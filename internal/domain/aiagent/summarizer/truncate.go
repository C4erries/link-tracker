package summarizer

import "unicode/utf8"

func Truncate(text string, threshold int) string {
	if utf8.RuneCountInString(text) <= threshold {
		return text
	}
	return string([]rune(text)[:threshold]) + "..."
}
