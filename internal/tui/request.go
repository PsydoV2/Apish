package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PsydoV2/Apish/internal/config"
)

// newRequest opens an empty request form. Auth is kept for the session.
func (m Model) newRequest() (Model, tea.Cmd) {
	m = m.applyEntry(config.HistoryEntry{Method: methods[0]})
	m.savedPath = ""
	return m.openRequest(menuView)
}

// openRequest shows the request form as it is. Esc leads back to origin.
func (m Model) openRequest(origin view) (Model, tea.Cmd) {
	m.activeView = requestView
	m.origin = origin
	m.historyIdx = -1
	return m.focusField(fieldURL)
}

func (m Model) method() string { return methods[m.methodIdx] }

// commitEdits takes over everything still being typed.
func (m Model) commitEdits() Model {
	m.params = m.params.commit()
	m.headers = m.headers.commit()
	m.bodyKV = m.bodyKV.commit()
	return m
}

// focusField moves the focus to f and blurs everything else.
func (m Model) focusField(f field) (Model, tea.Cmd) {
	m = m.commitEdits()
	m.urlInput.Blur()
	m.bodyInput.Blur()
	m.auth, _ = m.auth.focus(-1)
	m.activeField = f
	switch {
	case f == fieldURL:
		return m, m.urlInput.Focus()
	case f == fieldBody && m.bodyMode == bodyModeRaw:
		return m, m.bodyInput.Focus()
	}
	return m, nil
}

func (m Model) nextField() (Model, tea.Cmd) {
	if m.activeField == fieldBody || m.activeField == fieldAuth && !hasBody(m.method()) {
		return m.focusField(fieldURL)
	}
	return m.focusField(m.activeField + 1)
}

func (m Model) prevField() (Model, tea.Cmd) {
	if m.activeField == fieldURL {
		if hasBody(m.method()) {
			return m.focusField(fieldBody)
		}
		return m.focusField(fieldAuth)
	}
	return m.focusField(m.activeField - 1)
}

func (m Model) setMethod(i int) (Model, tea.Cmd) {
	m.methodIdx = i
	if m.activeField == fieldBody && !hasBody(m.method()) {
		return m.focusField(fieldURL)
	}
	return m, nil
}

func updateRequest(m Model, msg tea.Msg) (Model, tea.Cmd) {
	key, isKey := msg.(tea.KeyMsg)

	if m.loading {
		if isKey && key.String() == "esc" {
			m.cancel()
			m.loading = false
			m = m.withInfo("request canceled")
		}
		return m, nil
	}

	if isKey {
		switch s := key.String(); s {
		case "ctrl+s":
			return m.send()
		case "ctrl+y":
			m = m.commitEdits()
			req, err := m.spec().resolve(m.envs.VarMap())
			if err != nil {
				return m.withError(err), nil
			}
			return m, copyCmd(buildCurlCmd(req), "curl command")
		case "ctrl+o":
			return m.openSave()
		case "f1", "f2", "f3", "f4", "f5", "f6", "f7":
			return m.setMethod(int(s[1] - '1'))
		}
	}

	var cmd tea.Cmd
	handled := false
	switch m.activeField {
	case fieldURL:
		return updateURL(m, msg)
	case fieldParams:
		m.params, cmd, handled = m.params.update(msg)
	case fieldHeaders:
		m.headers, cmd, handled = m.headers.update(msg)
	case fieldAuth:
		m.auth, cmd, handled = m.auth.update(msg)
	case fieldBody:
		m, cmd, handled = updateBody(m, msg)
	}
	if handled || !isKey {
		return m, cmd
	}
	switch key.String() {
	case "tab", "enter":
		return m.nextField()
	case "shift+tab", "esc":
		return m.prevField()
	}
	return m, nil
}

func updateBody(m Model, msg tea.Msg) (_ Model, cmd tea.Cmd, handled bool) {
	key, isKey := msg.(tea.KeyMsg)
	if m.bodyMode == bodyModeKV {
		if isKey && !m.bodyKV.editing && (key.String() == "r" || key.String() == "ctrl+r") {
			m = m.setRawBody(kvToJSON(m.bodyKV.pairs))
			return m, m.bodyInput.Focus(), true
		}
		m.bodyKV, cmd, handled = m.bodyKV.update(msg)
		return m, cmd, handled
	}

	if isKey {
		switch key.String() {
		case "tab", "shift+tab", "esc":
			return m, nil, false
		case "ctrl+r":
			raw := m.rawBody()
			pairs, ok := jsonToKV(raw)
			if !ok && strings.TrimSpace(raw) != "" && strings.TrimSpace(raw) != "{}" {
				return m.withError(errors.New("only a JSON object can be edited as key-value pairs")), nil, true
			}
			m.bodyInput.Blur()
			m.bodyMode = bodyModeKV
			m.bodyKV = m.bodyKV.withPairs(pairs)
			return m, nil, true
		}
	}
	m.bodyInput, cmd = m.bodyInput.Update(msg)
	return m, cmd, true
}

func updateURL(m Model, msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	key, isKey := msg.(tea.KeyMsg)
	if !isKey {
		m.urlInput, cmd = m.urlInput.Update(msg)
		return m, cmd
	}
	// Parse a pasted command before the input turns its line breaks into blanks.
	if key.Paste && m.urlInput.Value() == "" && isCurl(string(key.Runes)) {
		if imported, err := m.importCurl(string(key.Runes)); err == nil {
			return imported, nil
		}
	}

	switch key.String() {
	case "esc":
		m.urlInput.Blur()
		m.activeView = m.origin
		return m, nil

	case "tab":
		return m.nextField()
	case "shift+tab":
		return m.prevField()

	case "enter":
		if val := m.urlInput.Value(); isCurl(val) {
			imported, err := m.importCurl(val)
			if errors.Is(err, errIncomplete) {
				// The terminal sends a multi-line paste line by line.
				m.urlInput.SetValue(val + " ")
				m.urlInput.CursorEnd()
				return m.withInfo("curl command continues ..."), nil
			}
			if err != nil {
				return m.withError(err), nil
			}
			return imported, nil
		}
		if hasBody(m.method()) && m.method() != "DELETE" {
			return m.focusField(fieldBody)
		}
		return m.send()

	case "up":
		if m.historyIdx < 0 {
			m.historyIdx = len(m.history.Entries)
		}
		if m.historyIdx == 0 || len(m.history.Entries) == 0 {
			m.historyIdx = min(m.historyIdx, len(m.history.Entries)-1)
			return m, nil
		}
		return m.showHistory(m.historyIdx - 1), nil

	case "down":
		if m.historyIdx < 0 {
			return m, nil
		}
		return m.showHistory(m.historyIdx + 1), nil
	}

	m.urlInput, cmd = m.urlInput.Update(msg)
	return m, cmd
}

// showHistory loads history entry i, or an empty request behind the newest one.
func (m Model) showHistory(i int) Model {
	m.savedPath = ""
	if i >= len(m.history.Entries) {
		m = m.applyEntry(config.HistoryEntry{Method: methods[0]})
		m.historyIdx = -1
		return m
	}
	m = m.applyEntry(m.history.Entries[i])
	m.historyIdx = i
	return m
}

// applyEntry fills the form from a stored request. Auth is left alone.
func (m Model) applyEntry(e config.HistoryEntry) Model {
	m.urlInput.SetValue(e.URL)
	m.urlInput.CursorEnd()
	m.methodIdx = max(slices.Index(methods, e.Method), 0)
	m.params = m.params.withPairs(e.Params)
	m.headers = m.headers.withPairs(e.Headers)
	m = m.setRawBody("")
	pairs, ok := jsonToKV(e.Body)
	if e.Body != "" && !ok {
		return m.setRawBody(e.Body)
	}
	m.bodyMode = bodyModeKV
	m.bodyKV = m.bodyKV.withPairs(pairs)
	return m
}

// setRawBody switches to the textarea and fills it.
func (m Model) setRawBody(s string) Model {
	m.bodyMode = bodyModeRaw
	m.bodyInput.SetValue(s)
	m.bodySource, m.bodyShown = s, m.bodyInput.Value()
	return m
}

// rawBody returns the textarea content. As long as it was not edited that is the
// exact original text, including tabs and line endings.
func (m Model) rawBody() string {
	if v := m.bodyInput.Value(); v != m.bodyShown {
		return v
	}
	return m.bodySource
}

func (m Model) importCurl(input string) (Model, error) {
	spec, err := parseCurlCmd(input)
	if err != nil {
		return m, err
	}
	m = m.applyEntry(config.HistoryEntry{
		URL: spec.url, Method: spec.method, Headers: spec.headers, Body: spec.body,
	})
	// Never combine the imported request with credentials of another one.
	m.auth = m.auth.withSpec(spec.auth)
	m.savedPath = ""
	m.historyIdx = -1
	return m.withInfo("curl command imported"), nil
}

func (m Model) spec() requestSpec {
	s := requestSpec{
		method:  m.method(),
		url:     strings.TrimSpace(m.urlInput.Value()),
		params:  m.params.pairs,
		headers: m.headers.pairs,
		auth:    m.auth.spec(),
		bodyKV:  m.bodyMode == bodyModeKV,
	}
	if hasBody(s.method) {
		if s.bodyKV {
			s.body = kvToJSON(m.bodyKV.pairs)
		} else {
			s.body = m.rawBody()
		}
	}
	return s
}

// entry returns s for storing, without auth.
func (s requestSpec) entry() config.HistoryEntry {
	return config.HistoryEntry{URL: s.url, Method: s.method, Params: s.params, Headers: s.headers, Body: s.body}
}

func (m Model) send() (Model, tea.Cmd) {
	m = m.commitEdits()
	spec := m.spec()
	req, err := spec.resolve(m.envs.VarMap())
	if err != nil {
		return m.withError(err), nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	if m.cancel != nil {
		m.cancel()
	}
	m.cancel = cancel
	m.reqID++
	m.loading = true
	m.sent = req
	m.history = m.history.Add(spec.entry(), m.settings.HistorySize)
	m.historyIdx = -1
	return m, tea.Batch(
		sendCmd(ctx, m.reqID, req, m.settings.Timeout()),
		saveCmd(config.HistoryWriter(m.history)),
	)
}

func viewRequest(m Model) string {
	title := titleStyle.Render("API Request")
	if m.savedPath != "" {
		title += subtitleStyle.Render("  " + truncate(m.savedPath, 40))
	}
	title = lipgloss.JoinHorizontal(lipgloss.Center, title, "  ", m.envBadge())

	if m.loading {
		return m.frame([]hint{{"Esc", "cancel"}}, title, "",
			loadingStyle.Render("⋯  Sending  ")+methodLabel(m.sent.Method)+"  "+
				subtitleStyle.Render(truncate(m.sent.URL, m.available()-25)), "")
	}

	badges := make([]string, len(methods))
	for i, method := range methods {
		badges[i] = methodBadge(method, i == m.methodIdx)
	}
	rows := []string{
		title,
		"",
		lipgloss.JoinHorizontal(lipgloss.Center, append(badges, subtitleStyle.Render("  F1–F7"))...),
		"",
	}

	section := func(f field, name, detail, summary string, content func() []string) {
		if m.activeField == f {
			rows = append(rows, expandedSectionHeader(name)+subtitleStyle.Render("  "+detail), "")
			rows = append(rows, content()...)
		} else {
			rows = append(rows, collapsedSection(name, summary))
		}
		rows = append(rows, "")
	}

	url := truncate(m.urlInput.Value(), m.available()-18)
	if url == "" {
		url = "(empty)"
	}
	history := ""
	if total := len(m.history.Entries); m.historyIdx >= 0 {
		history = fmt.Sprintf("history %d/%d", total-m.historyIdx, total)
	}
	section(fieldURL, "URL", history, url, func() []string { return []string{"      " + m.urlInput.View()} })
	section(fieldParams, "Params", "", m.params.summary(), func() []string { return []string{m.params.view()} })
	section(fieldHeaders, "Headers", "", m.headers.summary(), func() []string { return []string{m.headers.view()} })
	section(fieldAuth, "Auth", "", m.auth.summary(), m.auth.rows)
	if hasBody(m.method()) {
		if m.bodyMode == bodyModeRaw {
			summary := "(empty)"
			if n := len(m.rawBody()); n > 0 {
				summary = "raw, " + formatSize(n)
			}
			section(fieldBody, "Body", "raw", summary, func() []string { return []string{m.bodyInput.View()} })
		} else {
			section(fieldBody, "Body", "JSON fields", m.bodyKV.summary(), func() []string { return []string{m.bodyKV.view()} })
		}
	}
	return m.frame(requestHints(m), rows...)
}

func requestHints(m Model) []hint {
	var hints []hint
	switch m.activeField {
	case fieldURL:
		enter := "send"
		if hasBody(m.method()) && m.method() != "DELETE" {
			enter = "→ body"
		}
		return []hint{{"Enter", enter}, {"↑/↓", "history"}, {"Tab", "next"}, {"ctrl+s", "send"},
			{"ctrl+o", "save"}, {"ctrl+y", "copy curl"}, {"Esc", "back"}}
	case fieldParams:
		if hints = m.params.hints(); m.params.editing {
			return hints
		}
	case fieldHeaders:
		if hints = m.headers.hints(); m.headers.editing {
			return hints
		}
	case fieldAuth:
		hints = m.auth.hints()
	case fieldBody:
		if m.bodyMode == bodyModeRaw {
			hints = []hint{{"ctrl+r", "JSON fields"}}
		} else if hints = m.bodyKV.hints(); m.bodyKV.editing {
			return hints
		} else {
			hints = append(hints, hint{"r", "raw"})
		}
	}
	return append(hints, hint{"Tab", "next"}, hint{"Esc", "previous"}, hint{"ctrl+s", "send"})
}
