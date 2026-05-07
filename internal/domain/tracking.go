package domain

import "time"

type TrackState string

const (
	TrackStateIdle         TrackState = "idle"
	TrackStateAwaitingURL  TrackState = "awaiting_url"
	TrackStateAwaitingTags TrackState = "awaiting_tags"
)

type LinkSource string

const (
	LinkSourceUnknown               LinkSource = "unknown"
	LinkSourceGithubRepo            LinkSource = "github_repo"
	LinkSourceStackOverflowQuestion LinkSource = "stackoverflow_question"
)

type LinkID int64

type TrackedLink struct {
	ID                    LinkID
	URL                   string
	Source                LinkSource
	LastCheckedAt         time.Time
	LastObservedUpdatedAt time.Time
}

type Subscription struct {
	ChatID ChatID
	LinkID LinkID
	Tags   []string
}

type TrackSession struct {
	ChatID      ChatID
	State       TrackState
	PendingURL  string
	PendingTags []string
}
