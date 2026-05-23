package prioritizer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/prioritizer"
)

var defaultRules = prioritizer.Rules{
	HighKeywords: []string{"critical", "urgent", "breaking", "security"},
	LowKeywords:  []string{"minor", "typo", "chore", "docs"},
}

func TestPrioritizerClassify(t *testing.T) {
	t.Parallel()

	p := prioritizer.New(defaultRules)

	tests := []struct {
		name string
		text string
		want prioritizer.Priority
	}{
		// TC-1.1: high keyword wins even when low keyword also present
		{
			name: "high keyword present with low keyword",
			text: "critical fix for minor typo",
			want: prioritizer.PriorityHigh,
		},
		// TC-1.2: case-insensitive match
		{
			name: "case insensitive high",
			text: "CRITICAL security patch",
			want: prioritizer.PriorityHigh,
		},
		{
			name: "case insensitive low",
			text: "Docs update",
			want: prioritizer.PriorityLow,
		},
		// TC-1.3: empty text → MEDIUM
		{
			name: "empty text defaults to medium",
			text: "",
			want: prioritizer.PriorityMedium,
		},
		// keyword as substring
		{
			name: "high keyword as substring",
			text: "fix-critical-bug",
			want: prioritizer.PriorityHigh,
		},
		{
			name: "low keyword as substring",
			text: "fix-typo-in-readme",
			want: prioritizer.PriorityLow,
		},
		// no match → MEDIUM
		{
			name: "no matching keywords",
			text: "regular update to the service",
			want: prioritizer.PriorityMedium,
		},
		// explicit urgent
		{
			name: "urgent keyword",
			text: "urgent: fix the pipeline",
			want: prioritizer.PriorityHigh,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := p.Classify(tt.text)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPrioritizerEmptyRules(t *testing.T) {
	t.Parallel()

	p := prioritizer.New(prioritizer.Rules{})
	assert.Equal(t, prioritizer.PriorityMedium, p.Classify("critical urgent breaking"))
	assert.Equal(t, prioritizer.PriorityMedium, p.Classify(""))
}

func TestMaxPriority(t *testing.T) {
	t.Parallel()

	tests := []struct {
		a, b prioritizer.Priority
		want prioritizer.Priority
	}{
		{prioritizer.PriorityHigh, prioritizer.PriorityMedium, prioritizer.PriorityHigh},
		{prioritizer.PriorityMedium, prioritizer.PriorityHigh, prioritizer.PriorityHigh},
		{prioritizer.PriorityLow, prioritizer.PriorityMedium, prioritizer.PriorityMedium},
		{prioritizer.PriorityMedium, prioritizer.PriorityLow, prioritizer.PriorityMedium},
		{prioritizer.PriorityLow, prioritizer.PriorityLow, prioritizer.PriorityLow},
		{prioritizer.PriorityHigh, prioritizer.PriorityHigh, prioritizer.PriorityHigh},
		{prioritizer.PriorityMedium, prioritizer.PriorityMedium, prioritizer.PriorityMedium},
	}

	for _, tt := range tests {
		got := prioritizer.MaxPriority(tt.a, tt.b)
		assert.Equal(t, tt.want, got, "MaxPriority(%s, %s)", tt.a, tt.b)
	}
}
