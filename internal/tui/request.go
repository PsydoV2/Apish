package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/config"
)

// newRequest starts with an empty request form. Auth is kept for the session.
func (m Model) newRequest() (Model, tea.Cmd) {
	m = m.commitEdits()
	if m.unsent() {
		var ok bool
		if m, ok = m.ask("new", "this request was not sent or saved, press ctrl+n again to discard it"); !ok {
			return m, nil
		}
	}
	m = m.applyEntry(config.HistoryEntry{Method: methods[0]})
	m.saved = savedRef{}
	return m.openRequest(menuView)
}

func isEmpty(e config.HistoryEntry) bool {
	return e.URL == "" && e.Body == "" && len(e.Params) == 0 && len(e.Headers) == 0 && len(e.Captures) == 0
}

// unsent reports whether the form has content that is neither in the history
// nor in a collection.
func (m Model) unsent() bool {
	e := m.spec().entry()
	if isEmpty(e) || slices.ContainsFunc(m.history.Entries, e.SameRequest) {
		return false
	}
	return !slices.ContainsFunc(m.collections.Requests, func(r config.SavedRequest) bool { return e.SameRequest(r.Request) }) &&
		!slices.ContainsFunc(m.project.Requests, func(r config.SavedRequest) bool { return e.SameRequest(r.Request) })
}

// showRequest returns to the request form as it was left.
func (m Model) showRequest() (Model, tea.Cmd) {
	m.activeView = requestView
	return m.focusField(m.activeField)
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
	m.captures = m.captures.commit()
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

// fields returns the visible sections in their order.
func (m Model) fields() []field {
	if hasBody(m.method()) {
		return []field{fieldURL, fieldParams, fieldHeaders, fieldAuth, fieldBody, fieldCaptures}
	}
	return []field{fieldURL, fieldParams, fieldHeaders, fieldAuth, fieldCaptures}
}

// moveField focuses the section step places further, starting over at the end.
func (m Model) moveField(step int) (Model, tea.Cmd) {
	fields := m.fields()
	i := slices.Index(fields, m.activeField)
	return m.focusField(fields[(i+step+len(fields))%len(fields)])
}

func (m Model) nextField() (Model, tea.Cmd) { return m.moveField(1) }

func (m Model) prevField() (Model, tea.Cmd) { return m.moveField(-1) }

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
			req, err := m.spec().resolve(m.vars())
			if err != nil {
				return m.withError(err), nil
			}
			return m, copyCmd(buildCurlCmd(req), "curl command")
		case "ctrl+o":
			return m.openSave()
		case "ctrl+n":
			return m.newRequest()
		case "ctrl+e":
			return m.commitEdits().openEnvs(requestView), nil
		case "ctrl+f":
			return m.openHistory(requestView)
		case "ctrl+g":
			if !m.response.done {
				return m.withInfo("there is no response yet"), nil
			}
			m = m.commitEdits()
			m.activeView = responseView
			return m, nil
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
	case fieldCaptures:
		m.captures, cmd, handled = m.captures.update(msg)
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

// showHistory loads history entry i, or the draft behind the newest one.
func (m Model) showHistory(i int) Model {
	if m.historyIdx < 0 || m.historyIdx >= len(m.history.Entries) {
		m.draft = m.spec().entry()
	}
	m.saved = savedRef{}
	if i >= len(m.history.Entries) {
		m = m.applyEntry(m.draft)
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
	m.captures = m.captures.withPairs(e.Captures)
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
	m.saved = savedRef{}
	m.historyIdx = -1
	return m.withInfo("curl command imported"), nil
}

func (m Model) spec() requestSpec {
	s := requestSpec{
		method:   m.method(),
		url:      strings.TrimSpace(m.urlInput.Value()),
		params:   m.params.pairs,
		headers:  m.headers.pairs,
		auth:     m.auth.spec(),
		bodyKV:   m.bodyMode == bodyModeKV,
		captures: m.captures.pairs,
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
	return config.HistoryEntry{URL: s.url, Method: s.method, Params: s.params, Headers: s.headers, Body: s.body, Captures: s.captures}
}

func (m Model) send() (Model, tea.Cmd) {
	m = m.commitEdits()
	spec, vars := m.spec(), m.vars()
	req, err := spec.resolve(vars)
	if err != nil {
		return m.withError(err), nil
	}
	if missing := strings.Join(spec.missing(vars), ", "); missing != "" {
		var ok bool
		if m, ok = m.ask("send "+missing, missing+" is not set, press again to send it as it is"); !ok {
			return m, nil
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	if m.cancel != nil {
		m.cancel()
	}
	m.cancel = cancel
	m.reqID++
	m.loading = true
	m.sent = req
	m.sentEntry = spec.entry()
	entry := m.sentEntry
	entry.Sent = time.Now()
	m.history = m.history.Add(entry, m.settings.HistorySize)
	m.historyIdx = -1
	m, focus := m.showRequest()
	return m, tea.Batch(
		focus,
		sendCmd(ctx, m.reqID, req, m.settings.Timeout()),
		saveCmd(config.HistoryWriter(m.history)),
	)
}

func viewRequest(m Model) string {
	title := titleStyle.Render("Request")
	if m.saved.path != "" {
		title += subtitleStyle.Render("  " + truncate(m.saved.path, 40))
	}
	if badge := m.envBadge(); badge != "" {
		title += "  " + badge
	}
	if m.loading && !m.inSplit {
		return m.frame([]hint{{"Esc", "cancel"}}, title, "", sendingLine(m))
	}

	badges := make([]string, len(methods))
	for i, method := range methods {
		badges[i] = methodBadge(method, i == m.methodIdx)
	}
	warning := gap
	if missing := m.spec().missing(m.vars()); len(missing) > 0 {
		warning = warnStyle.Render(truncate("Not set: "+strings.Join(missing, ", "), m.available()))
	}
	rows := []string{title, "", warning, strings.Join(badges, ""), gap, ""}

	section := func(f field, name, detail, summary string, content func() []string) {
		if m.activeField == f {
			rows = append(rows, expandedSectionHeader(name)+subtitleStyle.Render("  "+detail), "")
			rows = append(rows, content()...)
			rows = append(rows, "", gap)
		} else {
			rows = append(rows, collapsedSection(name, summary), gap)
		}
	}

	url := truncate(m.urlInput.Value(), m.available()-20)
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
	section(fieldCaptures, "Capture", "set variables from the response", m.captures.summary(), func() []string { return []string{m.captures.view()} })
	return m.frame(requestHints(m), rows...)
}

func sendingLine(m Model) string {
	return loadingStyle.Render("⋯  Sending  ") + methodLabel(m.sent.Method) + "  " +
		subtitleStyle.Render(truncate(m.sent.URL, m.available()-25))
}

func requestHints(m Model) []hint {
	if m.loading {
		return []hint{{"Esc", "cancel"}}
	}
	var hints []hint
	switch m.activeField {
	case fieldURL:
		hints = []hint{{"Enter", "send"}, {"↑/↓", "history"}}
		if hasBody(m.method()) && m.method() != "DELETE" {
			hints[0].desc = "→ body"
		}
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
	case fieldCaptures:
		if hints = m.captures.hints(); m.captures.editing {
			return hints
		}
	case fieldBody:
		if m.bodyMode == bodyModeRaw {
			hints = []hint{{"ctrl+r", "JSON fields"}}
		} else if hints = m.bodyKV.hints(); m.bodyKV.editing {
			return hints
		} else {
			hints = append(hints, hint{"r", "raw"})
		}
	}
	hints = append(hints, hint{"Tab", "next"}, hint{"ctrl+s", "send"})
	if m.activeField == fieldURL {
		hints = append(hints, hint{"F1–F7", "method"}, hint{"ctrl+e", "environment"}, hint{"ctrl+f", "find in history"},
			hint{"ctrl+g", "last response"}, hint{"ctrl+o", "save"}, hint{"ctrl+n", "new"}, hint{"ctrl+y", "copy curl"})
	}
	return append(hints, hint{"Esc", "back"})
}
