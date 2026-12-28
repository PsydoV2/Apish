package tui

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PsydoV2/Apish/internal/httpclient"
)

// responsePane shows the last response.
type responsePane struct {
	resp        httpclient.Response
	err         error
	body        renderedBody
	vp          viewport.Model
	showHeaders bool

	searching bool // the search input is open
	input     textinput.Model
	query     *regexp.Regexp
	matches   []int // line numbers
	match     int   // index into matches
}

func newResponsePane() responsePane {
	in := newInput("search", 40)
	in.Prompt = "/ "
	return responsePane{input: in, vp: viewport.New(0, 0)}
}

func (m Model) handleResponse(msg responseMsg) (Model, tea.Cmd) {
	if !m.loading || msg.id != m.reqID {
		return m, nil // canceled in the meantime
	}
	m.loading = false
	m.cancel()
	m.activeView = responseView
	m.response = newResponsePane()
	m.response.resp, m.response.err, m.response.body = msg.resp, msg.err, msg.body
	m.response = m.response.refresh()
	if msg.resp.Truncated {
		m = m.withError(fmt.Errorf("response is larger than %s and was cut off", formatSize(httpclient.MaxBody)))
	}
	return m, nil
}

// refresh updates the viewport content.
func (r responsePane) refresh() responsePane {
	if r.showHeaders {
		r.vp.SetContent(strings.Join(headerLines(r.resp.Headers), "\n"))
		return r
	}
	lines := r.body.styled
	if len(r.matches) > 0 {
		lines = slices.Clone(lines)
		for _, i := range r.matches {
			lines[i] = r.query.ReplaceAllStringFunc(r.body.plain[i], func(s string) string { return matchStyle.Render(s) })
		}
	}
	r.vp.SetContent(strings.Join(lines, "\n"))
	return r
}

// search finds the lines containing text, ignoring case. Empty text ends the search.
func (r responsePane) search(text string) responsePane {
	r.matches, r.match, r.query = nil, 0, nil
	if text != "" {
		r.query = regexp.MustCompile("(?i)" + regexp.QuoteMeta(text))
		for i, line := range r.body.plain {
			if r.query.MatchString(line) {
				r.matches = append(r.matches, i)
			}
		}
	}
	r.showHeaders = false
	r = r.refresh()
	return r.jump(0)
}

// jump moves by step matches and scrolls to the result.
func (r responsePane) jump(step int) responsePane {
	if n := len(r.matches); n > 0 {
		r.match = (r.match + step + n) % n
		r.vp.SetYOffset(r.matches[r.match] - r.vp.Height/2)
	}
	return r
}

func (r responsePane) resize(m Model) responsePane {
	if m.activeView != responseView {
		return r
	}
	m.response.vp.Height = 1
	r.vp.Width = m.available()
	r.vp.Height = max(m.height-lipgloss.Height(viewResponse(m))+1, 3)
	r.vp.SetYOffset(r.vp.YOffset) // clamp to the new size
	return r
}

func updateResponse(m Model, msg tea.Msg) (Model, tea.Cmd) {
	r := m.response
	var cmd tea.Cmd
	key, isKey := msg.(tea.KeyMsg)

	if r.searching {
		if isKey && (key.String() == "enter" || key.String() == "esc") {
			r.searching = false
			r.input.Blur()
			if key.String() == "enter" {
				r = r.search(r.input.Value())
				if r.query != nil && len(r.matches) == 0 {
					m = m.withError(fmt.Errorf("%q not found", r.input.Value()))
				}
			}
			m.response = r
			return m, nil
		}
		r.input, cmd = r.input.Update(msg)
		m.response = r
		return m, cmd
	}

	if isKey {
		switch s := key.String(); s {
		case "esc", "q":
			if s == "esc" && r.query != nil {
				m.response = r.search("")
				return m, nil
			}
			m.activeView = menuView
			return m, nil
		case "e":
			return m.openRequest(m.origin)
		case "c":
			return m, copyCmd(buildCurlCmd(m.sent), "curl command")
		case "b":
			if r.err == nil {
				return m, copyCmd(r.resp.Body, "body")
			}
			return m, nil
		case "h":
			r.showHeaders = !r.showHeaders
			r = r.refresh()
			r.vp.GotoTop()
			m.response = r
			return m, nil
		case "/":
			if r.err == nil {
				r.searching = true
				cmd = r.input.Focus()
				r.input.CursorEnd()
			}
			m.response = r
			return m, cmd
		case "n":
			m.response = r.jump(1)
			return m, nil
		case "N":
			m.response = r.jump(-1)
			return m, nil
		}
	}
	r.vp, cmd = r.vp.Update(msg)
	m.response = r
	return m, cmd
}

func viewResponse(m Model) string {
	r := m.response
	request := methodLabel(m.sent.Method) + "  " +
		normalItemStyle.Render(truncate(m.sent.URL, m.available()-10))

	if r.err != nil {
		return m.frame([]hint{{"e", "edit"}, {"c", "copy curl"}, {"Esc", "menu"}},
			errorStyle.Render("✗  Request failed"),
			request,
			"",
			subtitleStyle.Width(m.available()).Render(r.err.Error()),
			"",
		)
	}

	label := labelStyle.Render("Body")
	switch {
	case r.showHeaders:
		label = labelStyle.Render("Headers")
	case r.searching:
		label = r.input.View()
	case len(r.matches) > 0:
		label += subtitleStyle.Render(fmt.Sprintf("  match %d of %d  (n/N)", r.match+1, len(r.matches)))
	}
	more := " "
	if !r.vp.AtBottom() {
		more = subtitleStyle.Render("▼  scroll for more")
	}
	toggle := "headers"
	if r.showHeaders {
		toggle = "body"
	}
	hints := []hint{{"j/k", "scroll"}, {"←/→", "sideways"}, {"h", toggle}, {"/", "search"}, {"c", "copy curl"},
		{"b", "copy body"}, {"e", "edit"}, {"Esc", "menu"}}
	if r.searching {
		hints = []hint{{"Enter", "search"}, {"Esc", "cancel"}}
	}
	return m.frame(hints,
		statusBadge(r.resp.StatusCode, r.resp.Status)+"   "+
			subtitleStyle.Render(formatDuration(r.resp.Duration)+"  ·  "+formatSize(r.resp.Size)),
		request,
		"",
		label,
		"",
		r.vp.View(),
		more,
	)
}

// headerLines renders headers sorted by name.
func headerLines(headers http.Header) []string {
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var lines []string
	for _, k := range keys {
		for _, v := range headers[k] {
			lines = append(lines, labelStyle.Render(k)+"  "+normalItemStyle.Render(sanitize(v)))
		}
	}
	if len(lines) == 0 {
		return []string{subtitleStyle.Render("(no headers)")}
	}
	return lines
}
