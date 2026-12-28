package tui

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/PsydoV2/Apish/internal/httpclient"
)

func TestJSONRoundTrip(t *testing.T) {
	for _, in := range []string{
		`{"a":{"b":1},"list":[1,"x",null]}`,
		`{"zip":"01234","num":"123","flag":"true","nothing":"null","obj":"{\"a\":1}"}`,
		`{"n":123,"f":1.50,"big":12345678901234567890,"t":true,"z":null}`,
		`{"z":1,"a":2,"m":3}`,
		`{"s":"","quoted":"\"x\"","line":"a\nb","space":" 5 ","html":"<a&b>"}`,
	} {
		pairs, ok := jsonToKV(in)
		if !ok {
			t.Errorf("%s: not converted", in)
			continue
		}
		var got strings.Builder
		if err := compactInto(&got, kvToJSON(pairs)); err != nil || got.String() != in {
			t.Errorf("got  %s\nwant %s (%v)", got.String(), in, err)
		}
	}
}

func compactInto(b *strings.Builder, s string) error {
	dec := json.NewDecoder(strings.NewReader(s))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	inString := false
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case inString && c == '\\':
			b.WriteByte(c)
			i++
			b.WriteByte(raw[i])
			continue
		case c == '"':
			inString = !inString
		case !inString && (c == ' ' || c == '\n'):
			continue
		}
		b.WriteByte(raw[i])
	}
	return nil
}

func TestJSONToKVRejects(t *testing.T) {
	for _, in := range []string{``, `[1]`, `"x"`, `null`, `{broken`, `{"":1}`, `{}`, `{"a":1} x`} {
		if pairs, ok := jsonToKV(in); ok {
			t.Errorf("%q: got %v", in, pairs)
		}
	}
}

func TestFormatValue(t *testing.T) {
	for in, want := range map[string]string{
		"42": "42", "-1.5e3": "-1.5e3", "true": "true", "null": "null", `"42"`: `"42"`, "[1]": "[1]",
		"01234": `"01234"`, "NaN": `"NaN"`, "Inf": `"Inf"`, "0x1p-2": `"0x1p-2"`, "+49": `"+49"`, "": `""`, "a b": `"a b"`,
	} {
		if got := formatValue(in); got != want {
			t.Errorf("formatValue(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestApplyVars(t *testing.T) {
	vars := map[string]string{"a": "1", "b": "{{a}}", "q": `x"y`}
	for in, want := range map[string]string{
		"{{a}}/{{ a }}": "1/1", "{{b}}": "{{a}}", "{{nope}}{{a}}": "{{nope}}1", "{{a": "{{a", "{{{a}}}": "{1}", "": "",
	} {
		if got := applyVars(in, vars); got != want {
			t.Errorf("applyVars(%q) = %q, want %q", in, got, want)
		}
	}
	spec := requestSpec{method: "POST", url: "x.test", body: kvToJSON([]kvPair{{Key: "k", Value: "{{q}}"}}), bodyKV: true}
	req, err := spec.resolve(vars)
	if err != nil || !json.Valid([]byte(req.Body)) {
		t.Errorf("body = %s, %v", req.Body, err)
	}
}

func TestResolve(t *testing.T) {
	req, err := requestSpec{
		method:  "GET",
		url:     "{{host}}/x?z=1&a=2#frag",
		params:  []kvPair{{Key: "tag", Value: "a b"}, {Key: "tag", Value: "{{t}}"}},
		headers: []kvPair{{Key: "X-A", Value: "1"}, {Key: "x-a", Value: "2"}, {Key: "Authorization", Value: "manual"}},
		auth:    authSpec{kind: authBearer, secret: "{{t}}"},
	}.resolve(map[string]string{"host": "api.test", "t": "tok"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://api.test/x?z=1&a=2&tag=a+b&tag=tok#frag"; req.URL != want {
		t.Errorf("URL = %s, want %s", req.URL, want)
	}
	want := http.Header{"X-A": {"1", "2"}, "Authorization": {"Bearer tok"}}
	if !reflect.DeepEqual(req.Headers, want) {
		t.Errorf("headers = %v, want %v", req.Headers, want)
	}
}

func TestBuildURLScheme(t *testing.T) {
	for in, want := range map[string]string{
		"localhost:3000/a": "http://localhost:3000/a", "127.0.0.1": "http://127.0.0.1", "[::1]:80": "http://[::1]:80",
		"api.test:8443": "https://api.test:8443", "http://x.test": "http://x.test",
		"x.test?u=http://y": "https://x.test?u=http://y",
	} {
		if got, err := buildURL(in, nil, nil); err != nil || got != want {
			t.Errorf("buildURL(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "http://", "http://a b"} {
		if got, err := buildURL(in, nil, nil); err == nil {
			t.Errorf("buildURL(%q) = %q, want an error", in, got)
		}
	}
}

func TestCurlRoundTrip(t *testing.T) {
	req := httpclient.Request{
		Method: "POST",
		URL:    "https://api.test/x?a=1&b=2",
		Headers: http.Header{
			"Content-Type": {"application/json"}, "X-Empty": {""}, "X-Multi": {"1", "2"},
		},
		Body: "{\n  \"a\": \"it's $HOME `id` \\\\ \\n\"\n}",
	}
	spec, err := parseCurlCmd(buildCurlCmd(req))
	if err != nil {
		t.Fatal(err)
	}
	got, err := spec.resolve(nil)
	if err != nil || !reflect.DeepEqual(got, req) {
		t.Errorf("got  %+v\nwant %+v (%v)", got, req, err)
	}
}

func TestParseCurl(t *testing.T) {
	form := []kvPair{{Key: "Content-Type", Value: "application/x-www-form-urlencoded"}}
	tests := []struct {
		in   string
		want requestSpec
	}{
		{"curl -sSLXPUT --max-time 5 -o out.txt x.test", requestSpec{method: "PUT", url: "x.test"}},
		{"curl x.test -d a=1 -d b=2", requestSpec{method: "POST", url: "x.test", body: "a=1&b=2", headers: form}},
		{"curl -G x.test?z=1 -d a=1 --data-urlencode 'q=a b'", requestSpec{method: "GET", url: "x.test?z=1&a=1&q=a+b"}},
		{"curl -I --url x.test", requestSpec{method: "HEAD", url: "x.test"}},
		{"curl -u me:pa:ss x.test", requestSpec{method: "GET", url: "x.test", auth: authSpec{kind: authBasic, name: "me", secret: "pa:ss"}}},
		{"curl x.test --json '{\"a\":1}'", requestSpec{method: "POST", url: "x.test", body: `{"a":1}`,
			headers: []kvPair{{Key: "Accept", Value: "application/json"}, {Key: "Content-Type", Value: "application/json"}}}},
		{"curl -X POST \\\n  'x.test' \\\r\n  -HA:1", requestSpec{method: "POST", url: "x.test", headers: []kvPair{{Key: "A", Value: "1"}}}},
		{"curl -X POST \\   x.test", requestSpec{method: "POST", url: "x.test"}},
		{`curl x.test --data-raw $'it\'s\n\u00e4' -H 'Content-Type: text/plain'`, requestSpec{method: "POST", url: "x.test",
			body: "it's\nä", headers: []kvPair{{Key: "Content-Type", Value: "text/plain"}}}},
		{"curl x.test --compressed -H 'Accept-Encoding: br'", requestSpec{method: "GET", url: "x.test", headers: []kvPair{}}},
		{"curl -d '' x.test", requestSpec{method: "POST", url: "x.test"}},
	}
	for _, tt := range tests {
		if got, err := parseCurlCmd(tt.in); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s\ngot  %+v, %v\nwant %+v", tt.in, got, err, tt.want)
		}
	}

	for _, in := range []string{"curl -v", "curl -F a=@f x.test", "curl -d @f x.test", "curl -X FOO x.test", "curl x.test -H"} {
		if _, err := parseCurlCmd(in); err == nil {
			t.Errorf("%s: expected an error", in)
		}
	}
	for _, in := range []string{`curl x.test \`, "curl x.test -d 'a", `curl x.test -d "a`, "curl x.test -d $'a"} {
		if _, err := parseCurlCmd(in); !errors.Is(err, errIncomplete) {
			t.Errorf("%s: got %v, want errIncomplete", in, err)
		}
	}
}

func TestRenderBody(t *testing.T) {
	r := renderBody("{\"a\":1}\x1b[2J\r\n\tx", "text/yaml")
	if len(r.plain) != len(r.styled) || len(r.plain) != 2 {
		t.Errorf("lines: %d plain, %d styled", len(r.plain), len(r.styled))
	}
	if strings.Contains(strings.Join(r.styled, ""), "\x1b[2J") {
		t.Error("escape sequence was not removed")
	}
	if r := renderBody("a\x00b", ""); !strings.HasPrefix(r.plain[0], "(binary") {
		t.Errorf("got %q", r.plain)
	}
}
