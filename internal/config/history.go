package config

import (
	"reflect"
	"slices"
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
}

// History is the list of sent requests, oldest first.
type History struct {
	Entries []HistoryEntry `json:"entries"`
}

// Add returns the history with entry appended, limited to the newest limit
// entries. An entry equal to the last one is skipped.
func (h History) Add(entry HistoryEntry, limit int) History {
	entries := slices.Clone(h.Entries)
	if n := len(entries); n == 0 || !reflect.DeepEqual(entries[n-1], entry) {
		entries = append(entries, entry)
	}
	if limit > 0 && len(entries) > limit {
		entries = entries[len(entries)-limit:]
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
