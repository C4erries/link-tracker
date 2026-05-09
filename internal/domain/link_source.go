package domain

import (
	"net/url"
	"strings"
)

const (
	githubRepoSegments      = 2 // owner/repo
	stackoverflowMinSegment = 2 // questions/<id>
)

func DetectLinkSource(rawURL string) LinkSource {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(rawURL))
	if err != nil {
		return LinkSourceUnknown
	}

	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	segments := pathSegments(parsed.Path)

	switch host {
	case "github.com":
		if len(segments) == githubRepoSegments {
			return LinkSourceGithubRepo
		}
	case "stackoverflow.com":
		if len(segments) >= stackoverflowMinSegment && (segments[0] == "questions" || segments[0] == "q") && isDigits(segments[1]) {
			return LinkSourceStackOverflowQuestion
		}
	}

	return LinkSourceUnknown
}

func pathSegments(path string) []string {
	raw := strings.Split(strings.Trim(path, "/"), "/")

	segments := make([]string, 0, len(raw))
	for _, part := range raw {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		segments = append(segments, part)
	}

	return segments
}

func isDigits(value string) bool {
	if value == "" {
		return false
	}

	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}
