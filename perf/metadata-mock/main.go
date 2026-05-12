package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAddr             = ":8099"
	defaultUpdatedAtRFC3339 = "2026-01-01T00:00:00Z"
	defaultUpdatedAtUnix    = int64(1767225600)
	reposResource           = "repos"
	readHeaderTimeout       = 5 * time.Second
	stackOverflowMinSeg     = 2
)

func main() {
	addr := flag.String("addr", defaultAddr, "http listen address")

	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/", handle)

	server := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	log.Printf("metadata mock listening on %s", *addr)
	log.Fatal(server.ListenAndServe())
}

func handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}

	segments := pathSegments(r.URL.Path)
	if len(segments) == 0 {
		http.NotFound(w, r)
		return
	}

	switch segments[0] {
	case reposResource:
		handleGitHub(w, r, segments)
	case "questions":
		handleStackOverflow(w, r, segments)
	default:
		http.NotFound(w, r)
	}
}

func handleGitHub(w http.ResponseWriter, _ *http.Request, segments []string) {
	switch {
	case len(segments) == 3 && segments[0] == reposResource:
		writeJSON(w, map[string]any{
			"updated_at": defaultUpdatedAtRFC3339,
		})
	case len(segments) == 4 && segments[0] == reposResource && segments[3] == "issues":
		writeJSON(w, []any{})
	default:
		writeNotFound(w)
	}
}

func handleStackOverflow(w http.ResponseWriter, _ *http.Request, segments []string) {
	if len(segments) < stackOverflowMinSeg {
		writeNotFound(w)
		return
	}

	if _, err := strconv.ParseInt(segments[1], 10, 64); err != nil {
		writeNotFound(w)
		return
	}

	switch {
	case len(segments) == stackOverflowMinSeg:
		writeJSON(w, map[string]any{
			"items": []map[string]any{
				{
					"last_activity_date": defaultUpdatedAtUnix,
					"title":              "Load test question",
				},
			},
		})
	case len(segments) == 3 && (segments[2] == "answers" || segments[2] == "comments"):
		writeJSON(w, map[string]any{
			"items": []any{},
		})
	default:
		writeNotFound(w)
	}
}

func writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(body)
}

func writeNotFound(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNotFound)
}

func pathSegments(path string) []string {
	raw := strings.Split(strings.Trim(path, "/"), "/")

	segments := make([]string, 0, len(raw))
	for _, segment := range raw {
		if segment == "" {
			continue
		}

		segments = append(segments, segment)
	}

	return segments
}
