package capture

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const body = `{"data":{"token":"abc","n":12345678901234567890,"ok":true,"none":null,
	"items":[{"id":1},{"id":2,"tags":["x","y"]}]},"odd key.x":{"ü\"":"q"},"e":[]}`

func TestLookup(t *testing.T) {
	headers := http.Header{"Location": {"/users/1", "/other"}}
	for source, want := range map[string]string{
		"data.token": "abc", "data.n": "12345678901234567890", "data.ok": "true",
		"data.items[1].tags[0]": "x", "data.items[0]": `{"id":1}`, `["odd key.x"]["ü\""]`: "q",
		`data["token"]`: "abc", " data.token ": "abc", "header:location": "/users/1",
	} {
		if got, err := Lookup(source, body, headers); err != nil || got != want {
			t.Errorf("Lookup(%s) = %q, %v, want %q", source, got, err, want)
		}
	}
	for _, source := range []string{
		"", ".", "data.", "data..token", "data[", "data[x]", "data[-1]", `data["x`, "data[0]x", // invalid
		"nope", "data.items[2]", "data.token.x", "data.token[0]", "data.none", "header:X-Nope",
	} {
		if got, err := Lookup(source, body, headers); err == nil {
			t.Errorf("Lookup(%s) = %q, want an error", source, got)
		}
	}
	if got, err := Lookup("[1]", `["a","b"]`, nil); err != nil || got != "b" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := Lookup("a", "<html>", nil); err == nil {
		t.Error("expected an error for HTML")
	}
}

func TestListMatchesLookup(t *testing.T) {
	headers := http.Header{"X-B": {"2"}, "X-A": {"1"}}
	var sources []string
	for _, v := range List(body, headers) {
		sources = append(sources, v.Source)
		if got, err := Lookup(v.Source, body, headers); err != nil || got != v.Text {
			t.Errorf("Lookup(%s) = %q, %v, want %q", v.Source, got, err, v.Text)
		}
	}
	want := `data.token data.n data.ok data.items[0].id data.items[1].id data.items[1].tags[0] data.items[1].tags[1] ["odd key.x"]["ü\""] header:X-A header:X-B`
	if got := strings.Join(sources, " "); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestListLimit(t *testing.T) {
	big := "[" + strings.Repeat("[1,2],", maxValues) + "3]"
	if n := len(List(big, http.Header{"A": {"1"}})); n != maxValues+1 {
		t.Error(fmt.Sprint("got ", n, " values"))
	}
}
