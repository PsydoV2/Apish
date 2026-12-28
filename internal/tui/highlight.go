package tui

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"

	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
)

// maxHighlight is the body size up to which syntax highlighting is applied.
const maxHighlight = 512 << 10

// renderedBody is a body prepared for display, line by line.
type renderedBody struct {
	plain  []string // used for searching
	styled []string // same number of lines, with colors
}

// renderBody pretty-prints, sanitizes and highlights a body.
func renderBody(body, contentType string) renderedBody {
	if strings.ContainsRune(body, 0) {
		line := []string{"(binary data, " + formatSize(len(body)) + ")"}
		return renderedBody{plain: line, styled: line}
	}
	lang := detectLanguage(body, contentType)
	text := sanitize(prettyPrint(body, lang))
	r := renderedBody{plain: strings.Split(text, "\n")}
	r.styled = r.plain
	if len(text) <= maxHighlight {
		// Lexers may add a trailing newline.
		if styled := strings.Split(chromaHighlight(text, lang), "\n"); len(styled) >= len(r.plain) {
			r.styled = styled[:len(r.plain)]
		}
	}
	return r
}

// sanitize removes control characters, so that a body cannot send escape
// sequences to the terminal, and expands tabs.
func sanitize(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(s)
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// detectLanguage derives the language from the Content-Type header and falls
// back to looking at the content.
func detectLanguage(body, contentType string) string {
	ct := strings.ToLower(contentType)
	for _, lang := range []string{"json", "html", "xml", "yaml"} {
		if strings.Contains(ct, lang) {
			return lang
		}
	}
	trimmed := strings.TrimSpace(body)
	switch {
	case strings.HasPrefix(trimmed, "{"), strings.HasPrefix(trimmed, "["):
		return "json"
	case strings.HasPrefix(trimmed, "<"):
		return "html"
	}
	return "text"
}

// prettyPrint indents JSON and returns everything else unchanged.
func prettyPrint(body, lang string) string {
	var buf bytes.Buffer
	if lang != "json" || json.Indent(&buf, []byte(body), "", "  ") != nil {
		return body
	}
	return buf.String()
}

// chromaHighlight adds ANSI colors, or returns body unchanged if that fails.
func chromaHighlight(body, lang string) string {
	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	theme := "dracula"
	if !lipgloss.HasDarkBackground() {
		theme = "github"
	}
	iterator, err := lexer.Tokenise(nil, body)
	if err != nil {
		return body
	}
	var buf bytes.Buffer
	if err := formatters.Get("terminal256").Format(&buf, styles.Get(theme), iterator); err != nil {
		return body
	}
	return buf.String()
}
