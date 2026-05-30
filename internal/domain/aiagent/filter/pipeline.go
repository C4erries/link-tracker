package filter

import (
	"strings"
	"unicode/utf8"
)

type Reason string

const (
	ReasonMinLength      Reason = "min_length"
	ReasonExcludedAuthor Reason = "excluded_author"
	ReasonStopWord       Reason = "stop_word"
)

type Result struct {
	Passed bool
	Reason Reason
}

type Pipeline struct {
	rules Rules
}

func NewPipeline(rules Rules) *Pipeline {
	return &Pipeline{rules: rules}
}

func (p *Pipeline) Apply(title, description, author string) Result {
	if p.rules.MinLength > 0 && utf8.RuneCountInString(description) < p.rules.MinLength {
		return Result{Passed: false, Reason: ReasonMinLength}
	}

	for _, excluded := range p.rules.ExcludedAuthors {
		if strings.EqualFold(author, excluded) {
			return Result{Passed: false, Reason: ReasonExcludedAuthor}
		}
	}

	if len(p.rules.StopWords) > 0 {
		tokens := Tokenize(title + " " + description)
		for _, sw := range p.rules.StopWords {
			if _, ok := tokens[strings.ToLower(sw)]; ok {
				return Result{Passed: false, Reason: ReasonStopWord}
			}
		}
	}

	return Result{Passed: true}
}
