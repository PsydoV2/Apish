package tui

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/capture"
	"github.com/PsydoV2/Apish/internal/config"
)

// pickState is the screen to pick a value from the response.
type pickState struct {
	values []capture.Value
	cursor int
	filter textinput.Model
	naming bool // a value was chosen and its variable is being named
	chosen capture.Value
	name   textinput.Model
}

func newPickState() pickState {
	return pickState{filter: newInput("filter by path or value", 50), name: newInput("variable", 40)}
}

var (
	varName     = regexp.MustCompile(`^[\w.-]+$`)
	notVarChars = regexp.MustCompile(`[^\w.-]+`)
	lastKey     = regexp.MustCompile(`[\w-]+`)
)

func (m Model) hasEnv() bool { return m.envs.Active >= 0 && m.envs.Active < len(m.envs.Envs) }

// vars returns the variables for resolving a request.
func (m Model) vars() map[string]string {
	if !m.hasEnv() {
		return m.sessionVars
	}
	return m.envs.VarMap()
}

// setVar stores a captured value in the active environment. Without one it is
// only kept until apish exits.
func (m Model) setVar(name, value string) (Model, tea.Cmd) {
	if !m.hasEnv() {
		vars := map[string]string{name: value}
		for k, v := range m.sessionVars {
			if k != name {
				vars[k] = v
			}
		}
		m.sessionVars = vars
		return m, nil
	}
	m.envs = m.envs.WithVar(name, value)
	return m, saveCmd(config.EnvsWriter(m.envs))
}

// capturedInto tells where setVar stores values.
func (m Model) capturedInto() string {
	if m.hasEnv() {
		return "in " + cmp.Or(m.envs.ActiveName(), "the active environment")
	}
	return "until apish exits, as no environment is active"
}

// runCaptures applies the capture rules of the request to its response.
func (m Model) runCaptures() (Model, tea.Cmd) {
	resp := m.response.resp
	if m.response.err != nil || resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return m, nil // keep the old values
	}
	var names []string
	var errs []error
	var cmd tea.Cmd
	for _, rule := range m.response.entry.Captures {
		name := strings.TrimSpace(rule.Key)
		if name == "" {
			continue
		}
		if !varName.MatchString(name) {
			errs = append(errs, fmt.Errorf("%q is not a valid variable name", name))
			continue
		}
		value, err := capture.Lookup(rule.Value, resp.Body, resp.Headers)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s not captured: %w", name, err))
			continue
		}
		m, cmd = m.setVar(name, value) // the last command saves all values
		names = append(names, name)
	}
	switch {
	case len(errs) > 0:
		m = m.withError(errors.Join(errs...))
	case len(names) > 0:
		m = m.withInfo("captured " + strings.Join(names, ", ") + " " + m.capturedInto())
	}
	return m, cmd
}

func (m Model) openPick() (Model, tea.Cmd) {
	values := capture.List(m.response.resp.Body, m.response.resp.Headers)
	if len(values) == 0 {
		return m.withError(errors.New("the response has no values to capture")), nil
	}
	m.pick = newPickState()
	m.pick.values = values
	m.activeView = pickView
	return m, m.pick.filter.Focus()
}

func (p pickState) matches() []capture.Value {
	words := strings.Fields(strings.ToLower(p.filter.Value()))
	return slices.DeleteFunc(slices.Clone(p.values), func(v capture.Value) bool {
		text := strings.ToLower(v.Source + " " + v.Text)
		return slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) })
	})
}

func updatePick(m Model, msg tea.Msg) (Model, tea.Cmd) {
	p := &m.pick
	var cmd tea.Cmd
	key, isKey := msg.(tea.KeyMsg)

	if p.naming {
		if isKey {
			switch key.String() {
			case "esc":
				p.naming = false
				return m, p.filter.Focus()
			case "enter":
				return m.addCapture()
			}
		}
		p.name, cmd = p.name.Update(msg)
		return m, cmd
	}

	if isKey {
		matches := p.matches()
		switch key.String() {
		case "esc":
			m.activeView = responseView
			return m, nil
		case "up":
			p.cursor = max(p.cursor-1, 0)
			return m, nil
		case "down":
			p.cursor = max(min(p.cursor+1, len(matches)-1), 0)
			return m, nil
		case "enter":
			if len(matches) == 0 {
				return m, nil
			}
			p.chosen, p.naming = matches[p.cursor], true
			keys := lastKey.FindAllString(strings.TrimRight(p.chosen.Source, "[]0123456789"), -1)
			if len(keys) > 0 {
				p.name.SetValue(notVarChars.ReplaceAllString(keys[len(keys)-1], "_"))
			}
			p.name.CursorEnd()
			p.filter.Blur()
			return m, p.name.Focus()
		}
		p.cursor = 0
	}
	p.filter, cmd = p.filter.Update(msg)
	return m, cmd
}

// addCapture sets the variable and adds the rule to the request, so that it is
// set again each time the request is sent.
func (m Model) addCapture() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.pick.name.Value())
	if !varName.MatchString(name) {
		return m.withError(errors.New("a variable name consists of letters, digits, _, - and .")), nil
	}
	m, cmd := m.setVar(name, m.pick.chosen.Text)
	m.activeView = responseView

	// The form may show another request by now.
	entry, sent := m.spec().entry(), m.response.entry
	entry.Captures, sent.Captures = nil, nil
	if !entry.SameRequest(sent) {
		return m.withInfo("captured " + name + " once " + m.capturedInto()), cmd
	}
	pairs := slices.DeleteFunc(slices.Clone(m.captures.pairs), func(p kvPair) bool { return p.Key == name })
	m.captures = m.captures.withPairs(append(pairs, kvPair{Key: name, Value: m.pick.chosen.Source}))
	return m.withInfo("captured " + name + " " + m.capturedInto()), cmd
}

func viewPick(m Model) string {
	p := m.pick
	title := titleStyle.Render("Capture a value")
	if p.naming {
		return m.frame([]hint{{"Enter", "capture"}, {"Esc", "back"}},
			title,
			"",
			labelStyle.Width(14).Render("Value")+normalItemStyle.Render(truncate(p.chosen.Text, m.available()-14)),
			"",
			labelStyle.Width(14).Render("From")+subtitleStyle.Render(truncate(p.chosen.Source, m.available()-14)),
			"",
			labelStyle.Width(14).Render("Variable")+p.name.View(),
			"",
			subtitleStyle.Render("Kept "+truncate(m.capturedInto(), m.available()-5)+"."),
			subtitleStyle.Render("Use it as {{variable}}. It is set again whenever the request is sent."),
		)
	}

	matches := p.matches()
	rows := []string{title + subtitleStyle.Render(fmt.Sprintf("  %d of %d", len(matches), len(p.values))), "", p.filter.View(), ""}
	if len(matches) == 0 {
		rows = append(rows, subtitleStyle.Render("Nothing found."))
	}
	width := m.available() * 2 / 5
	start, end := window(p.cursor, len(matches), max(m.height-14, 3))
	for i := start; i < end; i++ {
		mark, style := "  ", normalItemStyle
		if i == p.cursor {
			mark, style = cursorStyle.Render("> "), selectedItemStyle
		}
		rows = append(rows, mark+style.Width(width).Render(truncate(matches[i].Source, width-2))+
			subtitleStyle.Render(truncate(matches[i].Text, m.available()-width-2)))
	}
	return m.frame([]hint{{"type", "filter"}, {"↑/↓", "select"}, {"Enter", "choose"}, {"Esc", "back"}}, rows...)
}
