package prioritizer

import "strings"

type Priority string

const (
	PriorityLow    Priority = "LOW"
	PriorityMedium Priority = "MEDIUM"
	PriorityHigh   Priority = "HIGH"
)

type Rules struct {
	HighKeywords []string
	LowKeywords  []string
}

type Prioritizer struct {
	high map[string]struct{}
	low  map[string]struct{}
}

func New(rules Rules) *Prioritizer {
	p := &Prioritizer{
		high: make(map[string]struct{}, len(rules.HighKeywords)),
		low:  make(map[string]struct{}, len(rules.LowKeywords)),
	}
	for _, kw := range rules.HighKeywords {
		p.high[strings.ToLower(kw)] = struct{}{}
	}
	for _, kw := range rules.LowKeywords {
		p.low[strings.ToLower(kw)] = struct{}{}
	}
	return p
}

func (p *Prioritizer) Classify(text string) Priority {
	lower := strings.ToLower(text)
	for kw := range p.high {
		if strings.Contains(lower, kw) {
			return PriorityHigh
		}
	}
	for kw := range p.low {
		if strings.Contains(lower, kw) {
			return PriorityLow
		}
	}
	return PriorityMedium
}

func MaxPriority(a, b Priority) Priority {
	if rank(a) >= rank(b) {
		return a
	}
	return b
}

const (
	rankLow    = 0
	rankMedium = 1
	rankHigh   = 2
)

func rank(p Priority) int {
	switch p {
	case PriorityHigh:
		return rankHigh
	case PriorityMedium:
		return rankMedium
	case PriorityLow:
		return rankLow
	}
	return rankLow
}
