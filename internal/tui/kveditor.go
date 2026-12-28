package tui

import (
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// kvEditor edits a list of key-value pairs. It is used for query params, headers,
// the JSON body and environment variables. All methods return a modified copy.
type kvEditor struct {
	keyLabel, valLabel string
	visible            int // rows shown at once
	width              int

	pairs   []kvPair
	cursor  int
	editing bool
	onValue bool   // the value is focused, not the key
	added   bool   // the edited pair is new
	orig    kvPair // the edited pair before editing
	keyIn   textinput.Model
	valIn   textinput.Model
}

func newKVEditor(keyLabel, valLabel, keyHint string) kvEditor {
	return kvEditor{
		visible:  8,
		width:    60,
		keyLabel: keyLabel,
		valLabel: valLabel,
		keyIn:    newInput(keyHint, 22),
		valIn:    newInput("value", 26),
	}
}

func newInput(placeholder string, width int) textinput.Model {
	in := textinput.New()
	in.Placeholder = placeholder
	in.Width = width
	return in
}

// withPairs replaces all pairs and ends editing.
func (e kvEditor) withPairs(pairs []kvPair) kvEditor {
	e.pairs = slices.Clone(pairs)
	e.cursor = 0
	return e.stop()
}

// commit takes over what is currently being typed and ends editing.
func (e kvEditor) commit() kvEditor {
	if !e.editing {
		return e
	}
	e = e.store()
	if e.pairs[e.cursor] == (kvPair{}) {
		e = e.remove()
	}
	return e.stop()
}

// update handles a message. Keys the editor has no use for are not handled, so
// that the caller can use them for navigation.
func (e kvEditor) update(msg tea.Msg) (ed kvEditor, cmd tea.Cmd, handled bool) {
	key, isKey := msg.(tea.KeyMsg)
	if e.editing {
		if isKey {
			switch key.String() {
			case "esc":
				return e.cancel(), nil, true
			case "tab", "shift+tab":
				e, cmd = e.store().edit(!e.onValue)
				return e, cmd, true
			case "enter":
				if e.onValue {
					return e.commit(), nil, true
				}
				e, cmd = e.store().edit(true)
				return e, cmd, true
			}
		}
		if e.onValue {
			e.valIn, cmd = e.valIn.Update(msg)
		} else {
			e.keyIn, cmd = e.keyIn.Update(msg)
		}
		return e, cmd, true
	}
	if !isKey {
		return e, nil, false
	}

	switch key.String() {
	case "up", "k":
		e.cursor = max(e.cursor-1, 0)
	case "down", "j":
		e.cursor = max(min(e.cursor+1, len(e.pairs)-1), 0)
	case "n":
		e, cmd = e.add()
	case "enter":
		if len(e.pairs) == 0 {
			e, cmd = e.add()
			break
		}
		e.orig, e.added = e.pairs[e.cursor], false
		e, cmd = e.edit(false)
	case "d":
		if len(e.pairs) > 0 {
			e = e.remove()
		}
	default:
		return e, nil, false
	}
	return e, cmd, true
}

func (e kvEditor) add() (kvEditor, tea.Cmd) {
	e.pairs = append(slices.Clone(e.pairs), kvPair{})
	e.cursor = len(e.pairs) - 1
	e.orig, e.added = kvPair{}, true
	return e.edit(false)
}

func (e kvEditor) remove() kvEditor {
	e.pairs = slices.Delete(slices.Clone(e.pairs), e.cursor, e.cursor+1)
	e.cursor = max(min(e.cursor, len(e.pairs)-1), 0)
	return e
}

func (e kvEditor) edit(onValue bool) (kvEditor, tea.Cmd) {
	e.editing, e.onValue = true, onValue
	e.keyIn.SetValue(e.pairs[e.cursor].Key)
	e.valIn.SetValue(e.pairs[e.cursor].Value)
	if onValue {
		e.keyIn.Blur()
		return e, e.valIn.Focus()
	}
	e.valIn.Blur()
	return e, e.keyIn.Focus()
}

func (e kvEditor) store() kvEditor {
	e.pairs = slices.Clone(e.pairs)
	e.pairs[e.cursor] = kvPair{Key: e.keyIn.Value(), Value: e.valIn.Value()}
	return e
}

func (e kvEditor) cancel() kvEditor {
	if e.added {
		e = e.remove()
	} else {
		e.pairs = slices.Clone(e.pairs)
		e.pairs[e.cursor] = e.orig
	}
	return e.stop()
}

func (e kvEditor) stop() kvEditor {
	e.editing = false
	e.keyIn.Blur()
	e.valIn.Blur()
	return e
}

// hints returns the key hints for the current mode.
func (e kvEditor) hints() []hint {
	if e.editing {
		return []hint{{"Tab", "key ↔ value"}, {"Enter", "confirm"}, {"Esc", "cancel"}}
	}
	return []hint{{"n", "add"}, {"d", "delete"}, {"Enter", "edit"}}
}

// summary lists the keys, for the collapsed section.
func (e kvEditor) summary() string {
	var keys []string
	for _, p := range e.pairs {
		if p.Key != "" {
			keys = append(keys, p.Key)
		}
	}
	if len(keys) == 0 {
		return "(none)"
	}
	return truncate(strings.Join(keys, ", "), 40)
}

// resize fits the editor into the given width.
func (e kvEditor) resize(width, visible int) kvEditor {
	e.width, e.visible = max(width-6, 40), visible
	keyWidth := e.keyColumn()
	e.keyIn.Width = keyWidth - 5
	e.valIn.Width = e.width - keyWidth - 3
	// The inputs only recalculate their visible part when the cursor is set.
	e.keyIn.SetCursor(e.keyIn.Position())
	e.valIn.SetCursor(e.valIn.Position())
	return e
}

func (e kvEditor) keyColumn() int { return min(e.width*2/5, 40) }

func (e kvEditor) view() string {
	const indent = "      "
	if len(e.pairs) == 0 {
		return subtitleStyle.Render(indent + "(empty — press  n  to add)")
	}
	keyWidth := e.keyColumn()
	lines := []string{
		indent + labelStyle.Width(keyWidth).Render(e.keyLabel) + labelStyle.Render(e.valLabel),
		indent + divider(e.width),
	}
	start, end := window(e.cursor, len(e.pairs), e.visible)
	for i := start; i < end; i++ {
		p := e.pairs[i]
		if i == e.cursor && e.editing {
			lines = append(lines, indent+lipgloss.NewStyle().Width(keyWidth).Render(e.keyIn.View())+e.valIn.View())
			continue
		}
		mark, style := indent, normalItemStyle
		if i == e.cursor {
			mark, style = "    "+cursorStyle.Render("> "), selectedItemStyle
		}
		lines = append(lines, mark+style.Width(keyWidth).Render(truncate(p.Key, keyWidth-2))+style.Render(truncate(p.Value, e.width-keyWidth)))
	}
	if len(e.pairs) > e.visible {
		lines = append(lines, indent+position(e.cursor, len(e.pairs)))
	}
	return strings.Join(lines, "\n")
}
