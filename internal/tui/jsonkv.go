package tui

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"

	"github.com/PsydoV2/Apish/internal/config"
)

// kvPair is a single row of a kvEditor.
type kvPair = config.KV

// bodyMode tells how the request body is edited.
type bodyMode int

const (
	bodyModeKV  bodyMode = iota // structured key-value editor for JSON objects
	bodyModeRaw                 // free textarea
)

// kvToJSON turns the pairs into a formatted JSON object. Pairs without a key are
// skipped; without any pairs the result is empty.
func kvToJSON(pairs []kvPair) string {
	var lines []string
	for _, p := range pairs {
		if p.Key != "" {
			lines = append(lines, "  "+jsonString(p.Key)+": "+formatValue(p.Value))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "{\n" + strings.Join(lines, ",\n") + "\n}"
}

// formatValue returns v as JSON. Anything that is a JSON value already (number,
// true, null, object, array, quoted string) is kept, all else becomes a string.
// So 42 is a number, "42" and 01234 are strings.
func formatValue(v string) string {
	if v != "" && v == strings.TrimSpace(v) && json.Valid([]byte(v)) {
		return v
	}
	return jsonString(v)
}

// jsonToKV splits a JSON object into pairs, keeping order and exact values.
// kvToJSON is its inverse. ok is false if raw cannot be represented as pairs.
func jsonToKV(raw string) (pairs []kvPair, ok bool) {
	if !json.Valid([]byte(raw)) {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, false
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		key, isString := tok.(string)
		if !isString || key == "" || hasControl(key) {
			return nil, false
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, false
		}
		pairs = append(pairs, kvPair{Key: key, Value: displayValue(val)})
	}
	return pairs, len(pairs) > 0
}

// displayValue returns the editor text for a JSON value. Strings are shown
// without quotes unless they would then be read back as something else.
func displayValue(raw json.RawMessage) string {
	var s string
	if raw[0] == '"' && json.Unmarshal(raw, &s) == nil {
		if formatValue(s) == jsonString(s) && !hasControl(s) {
			return s
		}
		return jsonString(s)
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return string(raw)
	}
	return buf.String()
}

func hasControl(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }

// jsonString encodes s as a JSON string without escaping <, > and &.
func jsonString(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return `""` // unreachable: strings always encode
	}
	return strings.TrimSuffix(buf.String(), "\n")
}
