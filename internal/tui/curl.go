package tui

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PsydoV2/Apish/internal/httpclient"
)

// buildCurlCmd returns r as a curl command for POSIX shells.
func buildCurlCmd(r httpclient.Request) string {
	var b strings.Builder
	b.WriteString("curl")
	switch r.Method {
	case "GET":
	case "HEAD":
		b.WriteString(" --head") // -X HEAD would wait for a body
	default:
		b.WriteString(" -X " + r.Method)
	}
	keys := make([]string, 0, len(r.Headers))
	for k := range r.Headers {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		for _, v := range r.Headers[k] {
			if v == "" {
				b.WriteString(" -H " + shellQuote(k+";")) // curl's syntax for an empty header
				continue
			}
			b.WriteString(" -H " + shellQuote(k+": "+v))
		}
	}
	if r.Body != "" {
		b.WriteString(" --data-raw " + shellQuote(r.Body))
	}
	b.WriteString(" " + shellQuote(r.URL))
	return b.String()
}

// shellQuote quotes s so that a POSIX shell takes it literally.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// isCurl reports whether s looks like a curl command.
func isCurl(s string) bool {
	f := strings.Fields(s)
	return len(f) > 1 && (strings.EqualFold(f[0], "curl") || strings.EqualFold(f[0], "curl.exe"))
}

// errIncomplete means that the command continues on the next line.
var errIncomplete = errors.New("curl command is incomplete")

// curlLong maps the supported long options to their short form, or to
// themselves if there is none.
var curlLong = map[string]string{
	"--request": "X", "--header": "H", "--data": "d", "--data-ascii": "d", "--data-binary": "d",
	"--data-raw": "--data-raw", "--data-urlencode": "--data-urlencode", "--json": "--json",
	"--user": "u", "--user-agent": "A", "--referer": "e", "--cookie": "b", "--url": "--url",
	"--form": "F", "--form-string": "F", "--upload-file": "T", "--head": "I", "--get": "G",
	"--compressed": "--compressed", "--oauth2-bearer": "--oauth2-bearer",
}

// curlIgnoredArgs are options without a meaning for apish that take an argument.
var curlIgnoredArgs = []string{
	"--output", "--max-time", "--connect-timeout", "--cookie-jar", "--proxy", "--cacert", "--capath",
	"--cert", "--key", "--write-out", "--retry", "--retry-delay", "--retry-max-time", "--resolve",
	"--config", "--dump-header", "--limit-rate", "--max-redirs", "--interface", "--range",
	"--connect-to", "--ciphers", "--proxy-user", "--noproxy", "--cert-type", "--key-type", "--pass",
	"--speed-limit", "--speed-time", "--stderr", "--trace", "--trace-ascii", "--unix-socket", "--tls-max",
	"--aws-sigv4", "--dns-servers", "--keepalive-time", "--local-port", "--max-filesize", "--proto",
}

const (
	curlShortArgs = "XHduAebFTomxcEKwrDCPQtyYzU" // short options that take an argument
	curlWithArg   = "XHduAebFT"                  // those of them that matter
)

type curlParser struct {
	spec       requestSpec
	data       []string
	hasData    bool
	get        bool
	json       bool
	compressed bool
}

// parseCurlCmd converts a curl command into a request.
func parseCurlCmd(input string) (requestSpec, error) {
	tokens, err := shellTokenize(input)
	if err != nil {
		return requestSpec{}, err
	}
	if len(tokens) == 0 || !isCurl(tokens[0]+" x") {
		return requestSpec{}, errors.New("not a curl command")
	}

	var p curlParser
	for i := 1; i < len(tokens); i++ {
		tok := tokens[i]
		// next returns the argument of the current option.
		next := func() (string, error) {
			i++
			if i >= len(tokens) {
				return "", fmt.Errorf("curl option %s needs an argument", tok)
			}
			return tokens[i], nil
		}

		switch {
		case strings.HasPrefix(tok, "--"):
			name, arg, hasArg := strings.Cut(tok, "=")
			opt, known := curlLong[name]
			if !known {
				if slices.Contains(curlIgnoredArgs, name) && !hasArg {
					if _, err := next(); err != nil {
						return requestSpec{}, err
					}
				}
				continue
			}
			if opt != "I" && opt != "G" && opt != "--compressed" && !hasArg {
				if arg, err = next(); err != nil {
					return requestSpec{}, err
				}
			}
			if err := p.option(opt, arg); err != nil {
				return requestSpec{}, err
			}

		case len(tok) > 1 && tok[0] == '-':
			// Short options may be combined: -sSLXPOST
			for j := 1; j < len(tok); j++ {
				opt := tok[j : j+1]
				if !strings.Contains(curlShortArgs, opt) {
					if err := p.option(opt, ""); err != nil {
						return requestSpec{}, err
					}
					continue
				}
				arg := tok[j+1:]
				if arg == "" {
					if arg, err = next(); err != nil {
						return requestSpec{}, err
					}
				}
				if strings.Contains(curlWithArg, opt) {
					if err := p.option(opt, arg); err != nil {
						return requestSpec{}, err
					}
				}
				break
			}

		case p.spec.url == "":
			p.spec.url = tok
		}
	}
	return p.finish()
}

func (p *curlParser) option(opt, arg string) error {
	switch opt {
	case "X":
		p.spec.method = strings.ToUpper(arg)
	case "I":
		p.spec.method = "HEAD"
	case "G":
		p.get = true
	case "H":
		if strings.HasPrefix(arg, "@") {
			return errors.New("curl import: headers from a file are not supported")
		}
		key, val, found := strings.Cut(arg, ":")
		if !found {
			key = strings.TrimSuffix(key, ";")
		}
		p.header(strings.TrimSpace(key), strings.TrimSpace(val))
	case "A":
		p.header("User-Agent", arg)
	case "e":
		p.header("Referer", arg)
	case "b":
		if !strings.Contains(arg, "=") {
			return errors.New("curl import: cookies from a file are not supported")
		}
		p.header("Cookie", arg)
	case "u":
		user, pass, _ := strings.Cut(arg, ":")
		p.spec.auth = authSpec{kind: authBasic, name: user, secret: pass}
	case "--oauth2-bearer":
		p.spec.auth = authSpec{kind: authBearer, secret: arg}
	case "d", "--json":
		if strings.HasPrefix(arg, "@") {
			return errors.New("curl import: data from a file is not supported")
		}
		p.json = p.json || opt == "--json"
		p.data, p.hasData = append(p.data, arg), true
	case "--data-raw":
		p.data, p.hasData = append(p.data, arg), true
	case "--data-urlencode":
		name, val, found := strings.Cut(arg, "=")
		if !found {
			if strings.Contains(arg, "@") {
				return errors.New("curl import: data from a file is not supported")
			}
			name, val = "", arg
		}
		enc := url.QueryEscape(val)
		if name != "" {
			enc = name + "=" + enc
		}
		p.data, p.hasData = append(p.data, enc), true
	case "F", "T":
		return errors.New("curl import: file uploads and multipart forms are not supported")
	case "--url":
		p.spec.url = arg
	case "--compressed":
		p.compressed = true
	}
	return nil
}

func (p *curlParser) header(key, val string) {
	if key != "" {
		p.spec.headers = append(p.spec.headers, kvPair{Key: key, Value: val})
	}
}

func (p *curlParser) hasHeader(key string) bool {
	return slices.ContainsFunc(p.spec.headers, func(h kvPair) bool { return strings.EqualFold(h.Key, key) })
}

func (p *curlParser) finish() (requestSpec, error) {
	s := &p.spec
	if s.url == "" {
		return requestSpec{}, errors.New("curl import: no URL found")
	}
	if p.compressed {
		// net/http only decompresses if it asked for compression itself.
		s.headers = slices.DeleteFunc(s.headers, func(h kvPair) bool { return strings.EqualFold(h.Key, "Accept-Encoding") })
	}

	sep := "&"
	if p.json {
		sep = ""
	}
	data := strings.Join(p.data, sep)
	if p.get {
		if data != "" {
			s.url = appendQuery(s.url, data)
		}
		p.hasData = false
	}
	if s.method == "" {
		s.method = "GET"
		if p.hasData {
			s.method = "POST"
		}
	}
	if !slices.Contains(methods, s.method) {
		return requestSpec{}, fmt.Errorf("curl import: method %s is not supported", s.method)
	}
	if !p.hasData || data == "" {
		return *s, nil
	}
	if !hasBody(s.method) {
		return requestSpec{}, fmt.Errorf("curl import: a body with %s is not supported", s.method)
	}
	s.body = data
	contentType := "application/x-www-form-urlencoded"
	if p.json {
		contentType = "application/json"
		if !p.hasHeader("Accept") {
			p.header("Accept", "application/json")
		}
	}
	if !p.hasHeader("Content-Type") {
		p.header("Content-Type", contentType)
	}
	return *s, nil
}

func appendQuery(rawURL, query string) string {
	base, frag, hasFrag := strings.Cut(rawURL, "#")
	if strings.Contains(base, "?") {
		base += "&" + query
	} else {
		base += "?" + query
	}
	if hasFrag {
		base += "#" + frag
	}
	return base
}

// shellTokenize splits a command like a POSIX shell, including '…', "…" and $'…'.
//
// A lone backslash followed by a blank counts as a line continuation, because
// pasting into a single-line input turns the line break into a blank.
func shellTokenize(input string) ([]string, error) {
	var tokens []string
	var cur strings.Builder
	inToken := false
	flush := func() {
		if inToken {
			tokens = append(tokens, cur.String())
			cur.Reset()
			inToken = false
		}
	}

	for i := 0; i < len(input); i++ {
		c := input[i]
		switch {
		case isBlank(c):
			flush()

		case c == '\\':
			if i+1 >= len(input) {
				return nil, errIncomplete
			}
			i++
			switch next := input[i]; {
			case next == '\n' || next == '\r' || (isBlank(next) && !inToken):
				if next == '\r' && i+1 < len(input) && input[i+1] == '\n' {
					i++
				}
			default:
				inToken = true
				cur.WriteByte(next)
			}

		case c == '\'':
			end := strings.IndexByte(input[i+1:], '\'')
			if end < 0 {
				return nil, errIncomplete
			}
			inToken = true
			cur.WriteString(input[i+1 : i+1+end])
			i += end + 1

		case c == '$' && i+1 < len(input) && input[i+1] == '\'':
			n, err := ansiCQuote(input[i+2:], &cur)
			if err != nil {
				return nil, err
			}
			inToken = true
			i += n + 1

		case c == '"':
			inToken = true
			for i++; i < len(input) && input[i] != '"'; i++ {
				if input[i] == '\\' && i+1 < len(input) {
					switch input[i+1] {
					case '"', '\\', '$', '`':
						i++
					case '\n':
						i++
						continue
					}
				}
				cur.WriteByte(input[i])
			}
			if i >= len(input) {
				return nil, errIncomplete
			}

		default:
			inToken = true
			cur.WriteByte(c)
		}
	}
	flush()
	return tokens, nil
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// ansiCQuote decodes the content of $'…' into b and returns the number of bytes
// consumed, including the closing quote.
func ansiCQuote(s string, b *strings.Builder) (int, error) {
	simple := map[byte]byte{'n': '\n', 't': '\t', 'r': '\r', 'a': '\a', 'b': '\b', 'f': '\f', 'v': '\v', 'e': 27, '0': 0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			return i + 1, nil
		}
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		digits := map[byte]int{'x': 2, 'u': 4, 'U': 8}[s[i]]
		if digits > 0 {
			end := i + 1
			for end < len(s) && end-i-1 < digits && isHex(s[end]) {
				end++
			}
			n, err := strconv.ParseUint(s[i+1:end], 16, 32)
			if err != nil {
				return 0, fmt.Errorf("invalid escape sequence \\%c in curl command", s[i])
			}
			if s[i] == 'x' {
				b.WriteByte(byte(n))
			} else {
				b.Write(utf8.AppendRune(nil, rune(n)))
			}
			i = end - 1
			continue
		}
		if r, ok := simple[s[i]]; ok {
			b.WriteByte(r)
		} else {
			b.WriteByte(s[i])
		}
	}
	return 0, errIncomplete
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
