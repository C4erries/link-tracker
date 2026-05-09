package domain

import "time"

type LinkChangeKind string

const (
	LinkChangeKindIssue       LinkChangeKind = "issue"
	LinkChangeKindPullRequest LinkChangeKind = "pull_request"
	LinkChangeKindAnswer      LinkChangeKind = "answer"
	LinkChangeKindComment     LinkChangeKind = "comment"
)

type LinkChange struct {
	Kind      LinkChangeKind
	Title     string
	Author    string
	CreatedAt time.Time
	Preview   string
	URL       string
}

type LinkObservation struct {
	ObservedAt time.Time
	Changes    []LinkChange
}
