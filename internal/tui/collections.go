package tui

import (
	"errors"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/config"
)

// openSave asks for the name to save the current request under.
func (m Model) openSave() (Model, tea.Cmd) {
	m = m.commitEdits()
	if m.spec().url == "" {
		return m.withError(errors.New("nothing to save: URL is empty")), nil
	}
	m.activeView = saveView
	m.saveOverwrite = m.savedPath
	m.saveInput.SetValue(m.savedPath)
	m.saveInput.CursorEnd()
	return m, m.saveInput.Focus()
}

func updateSave(m Model, msg tea.Msg) (Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc":
			m.saveInput.Blur()
			return m.showRequest()
		case "enter":
			return m.saveRequest()
		}
	}
	var cmd tea.Cmd
	m.saveInput, cmd = m.saveInput.Update(msg)
	return m, cmd
}

func (m Model) saveRequest() (Model, tea.Cmd) {
	collection, name := config.SplitPath(m.saveInput.Value())
	if name == "" {
		return m.withError(errors.New("a name is required")), nil
	}
	spec := m.spec()
	auth, dropped := spec.auth.toConfig()
	saved := config.SavedRequest{Collection: collection, Name: name, Request: spec.entry(), Auth: auth}
	path := saved.Path()
	if m.collections.Index(path) >= 0 && m.saveOverwrite != path {
		m.saveOverwrite = path
		return m.withError(errors.New(path + " exists, press Enter again to overwrite")), nil
	}

	m.collections = m.collections.Put(saved)
	m.savedPath = path
	m.saveInput.Blur()
	m, focus := m.showRequest()
	m = m.withInfo("saved as " + path)
	if dropped {
		m = m.withInfo("saved without the secret, use a {{variable}} to keep it")
	}
	return m, tea.Batch(focus, saveCmd(config.CollectionsWriter(m.collections)))
}

func viewSave(m Model) string {
	return m.frame([]hint{{"Enter", "save"}, {"Esc", "cancel"}},
		titleStyle.Render("Save Request"),
		"",
		subtitleStyle.Render("Name as collection/name, e.g. users/create"),
		"",
		m.saveInput.View(),
		"",
	)
}

func updateCollections(m Model, msg tea.Msg) (Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	n := len(m.collections.Requests)
	switch key.String() {
	case "esc", "q":
		m.activeView = menuView
	case "up", "k":
		m.collCursor = max(m.collCursor-1, 0)
	case "down", "j":
		m.collCursor = max(min(m.collCursor+1, n-1), 0)
	case "enter":
		if n == 0 {
			return m, nil
		}
		saved := m.collections.Requests[m.collCursor]
		m = m.applyEntry(saved.Request)
		m.auth = m.auth.withSpec(authFromConfig(saved.Auth))
		m.savedPath = saved.Path()
		return m.openRequest(collectionsView)
	case "d":
		if n == 0 {
			return m, nil
		}
		name := m.collections.Requests[m.collCursor].Path()
		var ok bool
		if m, ok = m.ask("delete "+name, "press d again to delete "+name); !ok {
			return m, nil
		}
		m.collections = m.collections.Delete(m.collCursor)
		m.collCursor = max(min(m.collCursor, n-2), 0)
		return m, saveCmd(config.CollectionsWriter(m.collections))
	}
	return m, nil
}

func viewCollections(m Model) string {
	rows := []string{appHeader(), "", titleStyle.Render("Collections"), ""}
	reqs := m.collections.Requests
	if len(reqs) == 0 {
		rows = append(rows, subtitleStyle.Render("Nothing saved yet. Press ctrl+o in a request to save it."))
	}
	// Collection names take up rows as well, in the worst case one per request.
	start, end := window(m.collCursor, len(reqs), max(m.listRows()/2, 3))
	for i := start; i < end; i++ {
		r := reqs[i]
		if i == start || reqs[i-1].Collection != r.Collection {
			rows = append(rows, labelStyle.Render(truncate(r.Collection, 60)))
		}
		mark, style := "    ", normalItemStyle
		if i == m.collCursor {
			mark, style = cursorStyle.Render("  > "), selectedItemStyle
		}
		rows = append(rows, mark+methodLabel(r.Request.Method)+"  "+style.Render(truncate(r.Name, 28))+"  "+
			subtitleStyle.Render(truncate(r.Request.URL, max(m.available()-46, 10))))
	}
	if end-start < len(reqs) {
		rows = append(rows, position(m.collCursor, len(reqs)))
	}
	rows = append(rows, "")
	return m.frame([]hint{{"Enter", "open"}, {"d", "delete"}, {"Esc", "back"}}, rows...)
}
