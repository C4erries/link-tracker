package filter_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/filter"
)

func rules(minLength int, excluded, stopWords []string) filter.Rules {
	return filter.Rules{
		MinLength:       minLength,
		ExcludedAuthors: excluded,
		StopWords:       stopWords,
	}
}

// TC-2.1
func TestFilterPipeline_StopWords(t *testing.T) {
	t.Run("exact match drops message", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, []string{"spam"}))
		res := p.Apply("", "Buy spam now!", "alice")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonStopWord, res.Reason)
	})

	t.Run("case-insensitive stop word", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, []string{"Spam"}))
		res := p.Apply("", "buy SPAM now", "alice")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonStopWord, res.Reason)
	})

	t.Run("stop word is not triggered by substring (promo != promote)", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, []string{"promo"}))
		res := p.Apply("", "This promotes good practices", "alice")
		assert.True(t, res.Passed)
	})

	t.Run("stop word case-insensitive config key", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, []string{"ADS"}))
		res := p.Apply("", "check out these ads today", "alice")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonStopWord, res.Reason)
	})

	t.Run("no stop words configured - always passes", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, nil))
		res := p.Apply("", "Buy spam ads promo now!", "alice")
		assert.True(t, res.Passed)
	})

	t.Run("multiple stop words - first hit drops", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, []string{"safe", "spam", "ads"}))
		res := p.Apply("", "spam in the description", "alice")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonStopWord, res.Reason)
	})

	t.Run("stop word in title drops message even with clean body", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, []string{"spam"}))
		res := p.Apply("spam offer inside", "perfectly normal body text", "alice")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonStopWord, res.Reason)
	})

	t.Run("stop word only in body drops message with clean title", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, []string{"spam"}))
		res := p.Apply("normal title", "buy spam now", "alice")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonStopWord, res.Reason)
	})
}

// TC-2.2
func TestFilterPipeline_ExcludedAuthors(t *testing.T) {
	t.Run("exact excluded author drops message", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, []string{"bot-user"}, nil))
		res := p.Apply("", "some update", "bot-user")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonExcludedAuthor, res.Reason)
	})

	t.Run("case-insensitive excluded author", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, []string{"dependabot[bot]"}, nil))
		res := p.Apply("", "bump lodash", "Dependabot[bot]")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonExcludedAuthor, res.Reason)
	})

	t.Run("different author passes", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, []string{"bot-user"}, nil))
		res := p.Apply("", "some update", "real-user")
		assert.True(t, res.Passed)
	})

	t.Run("partial match is not excluded (substring)", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, []string{"bot"}, nil))
		res := p.Apply("", "update", "bot-user")
		assert.True(t, res.Passed)
	})

	t.Run("no excluded authors configured - always passes", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, nil))
		res := p.Apply("", "update", "bot-user")
		assert.True(t, res.Passed)
	})
}

// TC-2.3
func TestFilterPipeline_MinLength(t *testing.T) {
	t.Run("short ASCII text dropped", func(t *testing.T) {
		p := filter.NewPipeline(rules(20, nil, nil))
		res := p.Apply("", "short", "alice")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonMinLength, res.Reason)
	})

	t.Run("exactly min-length passes", func(t *testing.T) {
		text := strings.Repeat("a", 20)
		p := filter.NewPipeline(rules(20, nil, nil))
		res := p.Apply("", text, "alice")
		assert.True(t, res.Passed)
	})

	t.Run("cyrillic: rune count not byte count", func(t *testing.T) {
		cyrillic10 := "абвгдеёжзи" // 10 runes
		p := filter.NewPipeline(rules(20, nil, nil))
		res := p.Apply("", cyrillic10, "alice")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonMinLength, res.Reason)
	})

	t.Run("cyrillic: 20 runes passes min-length 20", func(t *testing.T) {
		cyrillic20 := strings.Repeat("я", 20)
		p := filter.NewPipeline(rules(20, nil, nil))
		res := p.Apply("", cyrillic20, "alice")
		assert.True(t, res.Passed)
	})

	t.Run("min-length 0 disabled - empty description passes", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, nil))
		res := p.Apply("", "", "alice")
		assert.True(t, res.Passed)
	})

	t.Run("min-length checks description only, not title", func(t *testing.T) {
		p := filter.NewPipeline(rules(20, nil, nil))
		longTitle := strings.Repeat("x", 30)
		res := p.Apply(longTitle, "short", "alice")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonMinLength, res.Reason)
	})
}

// TC-2.4
func TestFilterPipeline_AllPass(t *testing.T) {
	p := filter.NewPipeline(rules(10, []string{"bot-user"}, []string{"spam", "ads"}))
	res := p.Apply("normal title", "A perfectly normal update message here", "alice")
	assert.True(t, res.Passed)
}

func TestFilterPipeline_Combinatorial(t *testing.T) {
	t.Run("all filters disabled - everything passes", func(t *testing.T) {
		p := filter.NewPipeline(rules(0, nil, nil))
		cases := []struct{ desc, author string }{
			{"", "bot-user"},
			{"spam", "anyone"},
			{"x", ""},
		}
		for _, tc := range cases {
			res := p.Apply("", tc.desc, tc.author)
			assert.True(t, res.Passed, "expected pass for desc=%q author=%q", tc.desc, tc.author)
		}
	})

	t.Run("all filters enabled min-length checked first (short-circuit)", func(t *testing.T) {
		p := filter.NewPipeline(rules(100, []string{"bot-user"}, []string{"spam"}))
		res := p.Apply("", "spam", "bot-user")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonMinLength, res.Reason)
	})

	t.Run("all filters enabled - excluded-author checked after length", func(t *testing.T) {
		longDesc := strings.Repeat("x", 50)
		p := filter.NewPipeline(rules(20, []string{"bot-user"}, []string{"spam"}))
		res := p.Apply("", longDesc, "bot-user")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonExcludedAuthor, res.Reason)
	})

	t.Run("all filters enabled - stop-word checked last", func(t *testing.T) {
		longDesc := strings.Repeat("x", 40) + " spam"
		p := filter.NewPipeline(rules(20, []string{"bot-user"}, []string{"spam"}))
		res := p.Apply("", longDesc, "good-author")
		assert.False(t, res.Passed)
		assert.Equal(t, filter.ReasonStopWord, res.Reason)
	})
}

func TestTokenize(t *testing.T) {
	t.Run("splits on non-word characters", func(t *testing.T) {
		tokens := filter.Tokenize("hello, world! foo-bar")
		assert.Equal(t, map[string]struct{}{
			"hello": {},
			"world": {},
			"foo":   {},
			"bar":   {},
		}, tokens)
	})

	t.Run("lowercases all tokens", func(t *testing.T) {
		tokens := filter.Tokenize("Hello WORLD")
		_, hasHello := tokens["hello"]
		_, hasWorld := tokens["world"]
		assert.True(t, hasHello)
		assert.True(t, hasWorld)
	})

	t.Run("handles Cyrillic", func(t *testing.T) {
		tokens := filter.Tokenize("Привет мир")
		_, ok := tokens["привет"]
		assert.True(t, ok)
	})

	t.Run("handles numbers", func(t *testing.T) {
		tokens := filter.Tokenize("version 2 release")
		_, ok := tokens["2"]
		assert.True(t, ok)
	})

	t.Run("empty string returns empty set", func(t *testing.T) {
		tokens := filter.Tokenize("")
		assert.Empty(t, tokens)
	})
}
