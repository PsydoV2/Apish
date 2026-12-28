// Package capture extracts single values from responses.
//
// A source is either a path into a JSON body, such as data.items[0].id or
// data["odd key"], or a response header, such as header:Location.
package capture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const headerPrefix = "header:"

// maxValues is the number of values List returns at most.
const maxValues = 5000

// Value is a value found in a response.
type Value struct {
	Source string
	Text   string
}

var plainKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// Lookup returns the value source refers to. Strings are returned without
// quotes, objects and arrays as JSON.
func Lookup(source, body string, headers http.Header) (string, error) {
	source = strings.TrimSpace(source)
	if name, ok := strings.CutPrefix(source, headerPrefix); ok {
		if vals := headers.Values(strings.TrimSpace(name)); len(vals) > 0 {
			return vals[0], nil
		}
		return "", fmt.Errorf("the response has no header %s", name)
	}

	steps, err := parse(source)
	if err != nil {
		return "", err
	}
	cur := json.RawMessage(body)
	if !json.Valid(cur) {
		return "", errors.New("the response is not JSON")
	}
	notFound := fmt.Errorf("%s is not in the response", source)
	for _, step := range steps {
		switch step := step.(type) {
		case string:
			var obj map[string]json.RawMessage
			if json.Unmarshal(cur, &obj) != nil || obj[step] == nil {
				return "", notFound
			}
			cur = obj[step]
		case int:
			var list []json.RawMessage
			if json.Unmarshal(cur, &list) != nil || step >= len(list) {
				return "", notFound
			}
			cur = list[step]
		}
	}
	return text(cur)
}

func text(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	switch raw[0] {
	case 'n':
		return "", errors.New("the value is null")
	case '"':
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", fmt.Errorf("failed to read value: %w", err)
		}
		return s, nil
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return "", fmt.Errorf("failed to read value: %w", err)
	}
	return buf.String(), nil
}

// parse splits a path into object keys (string) and array indices (int).
func parse(path string) ([]any, error) {
	if path == "" {
		return nil, errors.New("the path is empty")
	}
	invalid := fmt.Errorf("invalid path %q", path)
	var steps []any
	for rest := path; rest != ""; {
		if rest[0] != '[' {
			if len(steps) > 0 {
				if rest[0] != '.' {
					return nil, invalid
				}
				rest = rest[1:]
			}
			end := strings.IndexAny(rest, ".[")
			if end < 0 {
				end = len(rest)
			}
			if end == 0 {
				return nil, invalid
			}
			steps = append(steps, rest[:end])
			rest = rest[end:]
			continue
		}

		rest = rest[1:]
		if strings.HasPrefix(rest, `"`) {
			dec := json.NewDecoder(strings.NewReader(rest))
			var key string
			if err := dec.Decode(&key); err != nil {
				return nil, invalid
			}
			steps = append(steps, key)
			rest = rest[dec.InputOffset():]
		} else {
			end := max(strings.IndexByte(rest, ']'), 0)
			i, err := strconv.ParseUint(rest[:end], 10, 31)
			if err != nil {
				return nil, invalid
			}
			steps = append(steps, int(i))
			rest = rest[end:]
		}
		if !strings.HasPrefix(rest, "]") {
			return nil, invalid
		}
		rest = rest[1:]
	}
	return steps, nil
}

// List returns all single values of a JSON body in their original order,
// followed by the headers. Null values are left out.
func List(body string, headers http.Header) []Value {
	var values []Value
	if json.Valid([]byte(body)) {
		dec := json.NewDecoder(strings.NewReader(body))
		dec.UseNumber()
		walk(dec, "", &values)
	}

	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		values = append(values, Value{Source: headerPrefix + name, Text: headers.Get(name)})
	}
	return values
}

// walk reads one valid JSON value. It returns early once there are enough values.
func walk(dec *json.Decoder, path string, values *[]Value) {
	tok, err := dec.Token()
	if err != nil || len(*values) >= maxValues {
		return
	}
	switch tok := tok.(type) {
	case json.Delim:
		for i := 0; dec.More() && len(*values) < maxValues; i++ {
			next := path + "[" + strconv.Itoa(i) + "]"
			if tok == '{' {
				key, err := dec.Token()
				if err != nil {
					return
				}
				next = join(path, key.(string))
			}
			walk(dec, next, values)
		}
		if len(*values) < maxValues {
			_, _ = dec.Token() // closing bracket; the input is known to be valid
		}
	case nil:
	default:
		if path != "" {
			*values = append(*values, Value{Source: path, Text: fmt.Sprint(tok)})
		}
	}
}

func join(path, key string) string {
	if !plainKey.MatchString(key) {
		quoted, err := json.Marshal(key)
		if err != nil {
			return path // unreachable: strings always encode
		}
		return path + "[" + string(quoted) + "]"
	}
	if path == "" {
		return key
	}
	return path + "." + key
}
