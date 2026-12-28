package config

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"
)

const historyFile = "history.json"

// KV is an ordered key-value pair, used for query params and headers.
type KV struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// HistoryEntry is a sent request as the user wrote it: {{variables}} are stored
// unresolved, and authentication is not stored at all.
type HistoryEntry struct {
	URL     string `json:"url"`
	Method  string `json:"method"`
	Params  []KV   `json:"params,omitempty"`
	Headers []KV   `json:"headers,omitempty"`
	Body    string `json:"body,omitempty"`

	// Captures maps variables to the response values they are set to, see package
	// capture.
	Captures []KV `json:"captures,omitempty"`

	// Only set in the history, not in collections.
	Sent     time.Time     `json:"sent,omitzero"`
	Status   int           `json:"status,omitempty"` // 0 = no response
	Duration time.Duration `json:"duration,omitempty"`
}

// SameRequest reports whether both entries describe the same request.
func (e HistoryEntry) SameRequest(o HistoryEntry) bool {
	return e.URL == o.URL && e.Method == o.Method && sameBody(e.Body, o.Body) &&
		slices.Equal(e.Captures, o.Captures) && slices.Equal(e.Params, o.Params) && slices.Equal(e.Headers, o.Headers)
}

// sameBody ignores the formatting of JSON.
func sameBody(a, b string) bool {
	if a == b {
		return true
	}
	var bufA, bufB bytes.Buffer
	return json.Compact(&bufA, []byte(a)) == nil && json.Compact(&bufB, []byte(b)) == nil && bytes.Equal(bufA.Bytes(), bufB.Bytes())
}

// History is the list of sent requests, oldest first.
type History struct {
	Entries []HistoryEntry `json:"entries"`
}

// Add returns the history with entry appended, limited to the newest limit
// entries. It replaces the last entry if that is the same request.
func (h History) Add(entry HistoryEntry, limit int) History {
	entries := slices.Clone(h.Entries)
	if n := len(entries); n > 0 && entries[n-1].SameRequest(entry) {
		entries[n-1] = entry
	} else {
		entries = append(entries, entry)
	}
	if limit > 0 && len(entries) > limit {
		entries = entries[len(entries)-limit:]
	}
	return History{Entries: entries}
}

// WithResult returns the history with the response noted in the newest entry.
func (h History) WithResult(status int, d time.Duration) History {
	entries := slices.Clone(h.Entries)
	if n := len(entries); n > 0 {
		entries[n-1].Status, entries[n-1].Duration = status, d
	}
	return History{Entries: entries}
}

// LoadHistory reads the history. It is empty on first start.
func LoadHistory() (History, error) {
	var h History
	if err := load(historyFile, &h); err != nil {
		return History{}, err
	}
	return h, nil
}

// HistoryWriter snapshots h and returns a function that saves it.
func HistoryWriter(h History) func() error { return writer(historyFile, h) }
