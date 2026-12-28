package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/config"
)

// savedRef identifies a saved request.
type savedRef struct {
	path      string // collection/name
	inProject bool
}

// projectMsg is the result of reading the project directory again.
type projectMsg struct {
	project config.Project
	err     error
}

func loadProjectCmd() tea.Msg {
	p, err := config.LoadProject()
	return projectMsg{project: p, err: err}
}

// openSave asks for the name and place to save the current request.
func (m Model) openSave() (Model, tea.Cmd) {
	m = m.commitEdits()
	if m.spec().url == "" {
		return m.withError(errors.New("nothing to save: URL is empty")), nil
	}
	m.activeView = saveView
	m.saveToProject = m.saved.inProject
	if m.saved.path == "" {
		m.saveToProject = m.project.Found
	}
	m.saveInput.SetValue(m.saved.path)
	m.saveInput.CursorEnd()
	return m, tea.Batch(m.saveInput.Focus(), loadProjectCmd) // files may have changed
}

func updateSave(m Model, msg tea.Msg) (Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc":
			m.saveInput.Blur()
			return m.showRequest()
		case "tab", "shift+tab":
			m.saveToProject = !m.saveToProject
			return m, nil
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
	req := config.SavedRequest{Collection: collection, Name: name, Request: spec.entry(), Auth: auth}
	ref := savedRef{path: req.Path(), inProject: m.saveToProject}

	exists := m.collections.Index(ref.path) >= 0
	var concerns []string
	if ref.inProject {
		exists = m.project.Index(ref.path) >= 0
		if names := literalSecrets(req.Request); len(names) > 0 {
			concerns = append(concerns, strings.Join(names, ", ")+" would be readable in the repository")
		}
	}
	if exists && ref != m.saved {
		concerns = append(concerns, ref.path+" exists")
	}
	if len(concerns) > 0 {
		question := strings.Join(concerns, " and ")
		var ok bool
		if m, ok = m.ask(fmt.Sprint("save ", ref, question), question+", press Enter again to save"); !ok {
			return m, nil
		}
	}

	var write func() error
	if ref.inProject {
		project, writeFile, err := m.project.Put(req)
		if err != nil {
			return m.withError(err), nil
		}
		m.project, write = project, writeFile
	} else {
		m.collections = m.collections.Put(req)
		write = config.CollectionsWriter(m.collections)
	}
	m.saved = ref
	m.saveInput.Blur()
	m, focus := m.showRequest()
	m = m.withInfo("saved as " + ref.path)
	if dropped {
		m = m.withInfo("saved without the secret, use a {{variable}} to keep it")
	}
	return m, tea.Batch(focus, saveCmd(write))
}

var secretName = regexp.MustCompile(`(?i)authorization|cookie|token|secret|passw|api[-_]?key`)

// literalSecrets lists the parts of a request that look like a secret and have a
// literal value instead of a {{variable}}.
func literalSecrets(e config.HistoryEntry) []string {
	body, _ := jsonToKV(e.Body)
	pairs := slices.Concat(e.Headers, e.Params, body)
	base, query, _ := strings.Cut(e.URL, "?")
	for _, part := range strings.Split(query, "&") {
		key, value, _ := strings.Cut(part, "=")
		pairs = append(pairs, kvPair{Key: key, Value: value})
	}
	var names []string
	for _, p := range pairs {
		if secretName.MatchString(p.Key) && p.Value != "" && !unresolvedVar.MatchString(p.Value) && !slices.Contains(names, p.Key) {
			names = append(names, p.Key)
		}
	}
	_, rest, _ := strings.Cut(base, "://")
	host, _, _ := strings.Cut(rest, "/")
	if user, _, ok := strings.Cut(host, "@"); ok && !unresolvedVar.MatchString(user) {
		names = append(names, "the login in the URL")
	}
	return names
}

func viewSave(m Model) string {
	personal, project := authActiveBadgeStyle, idleBadgeStyle
	where := "Only for you, in the apish config directory"
	if m.saveToProject {
		personal, project = project, personal
		where = "As a file in " + m.project.Dir
	}
	return m.frame([]hint{{"Enter", "save"}, {"Tab", "personal / project"}, {"Esc", "cancel"}},
		titleStyle.Render("Save Request"),
		"",
		"",
		labelStyle.Width(10).Render("Name")+m.saveInput.View(),
		strings.Repeat(" ", 10)+subtitleStyle.Render("collection/name, e.g. users/create"),
		"",
		labelStyle.Width(10).Render("Save to")+personal.Render("Personal")+" "+project.Render("Project"),
		strings.Repeat(" ", 10)+subtitleStyle.Width(max(m.available()-10, 10)).Render(where),
		"",
	)
}

// savedCount is the number of saved requests. In the list, those of the project
// come first.
func (m Model) savedCount() int { return len(m.project.Requests) + len(m.collections.Requests) }

func (m Model) savedAt(i int) (req config.SavedRequest, inProject bool) {
	if n := len(m.project.Requests); i >= n {
		return m.collections.Requests[i-n], false
	}
	return m.project.Requests[i], true
}

func (m Model) handleProject(msg projectMsg) Model {
	m.project = msg.project
	m.collCursor = max(min(m.collCursor, m.savedCount()-1), 0)
	if msg.err != nil {
		return m.withError(msg.err)
	}
	return m
}

func updateCollections(m Model, msg tea.Msg) (Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	n := m.savedCount()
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
		req, inProject := m.savedAt(m.collCursor)
		if !slices.Contains(methods, req.Request.Method) {
			return m.withError(fmt.Errorf("method %q is not supported", req.Request.Method)), nil
		}
		m = m.applyEntry(req.Request)
		m.auth = m.auth.withSpec(authFromConfig(req.Auth))
		m.saved = savedRef{path: req.Path(), inProject: inProject}
		return m.openRequest(collectionsView)
	case "d":
		if n > 0 {
			return m.deleteSaved()
		}
	}
	return m, nil
}

func (m Model) deleteSaved() (Model, tea.Cmd) {
	req, inProject := m.savedAt(m.collCursor)
	var ok bool
	if m, ok = m.ask(fmt.Sprint("delete ", inProject, req.Path()), "press d again to delete "+req.Path()); !ok {
		return m, nil
	}
	var write func() error
	if inProject {
		project, remove, err := m.project.Delete(m.collCursor)
		if err != nil {
			return m.withError(err), nil
		}
		m.project, write = project, remove
	} else {
		m.collections = m.collections.Delete(m.collCursor - len(m.project.Requests))
		write = config.CollectionsWriter(m.collections)
	}
	m.collCursor = max(min(m.collCursor, m.savedCount()-1), 0)
	return m, saveCmd(write)
}

func viewCollections(m Model) string {
	total := m.savedCount()
	rows := []string{titleStyle.Render("Collections") + subtitleStyle.Render(fmt.Sprintf("  %d saved requests", total)), ""}
	if total == 0 {
		rows = append(rows, subtitleStyle.Render("Nothing saved yet. Press ctrl+o in a request to save it."))
	}

	// Build all lines, then show the part around the selected one.
	var lines []string
	selected := 0
	for i := range total {
		r, inProject := m.savedAt(i)
		newPlace := i == 0 || i == len(m.project.Requests)
		if newPlace {
			place := "Personal"
			if inProject {
				place = "Project" + subtitleStyle.Render("  "+truncate(filepath.Base(filepath.Dir(m.project.Dir)), 40))
			}
			if i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, titleStyle.Render(place))
		}
		if !newPlace {
			prev, _ := m.savedAt(i - 1)
			newPlace = prev.Collection != r.Collection
		}
		if newPlace {
			lines = append(lines, "  "+labelStyle.Render(truncate(r.Collection, 60)))
		}
		mark, style := "      ", normalItemStyle
		if i == m.collCursor {
			mark, style = cursorStyle.Render("    > "), selectedItemStyle
			selected = len(lines)
		}
		lines = append(lines, mark+style.Width(32).Render(truncate(r.Name, 30))+
			methodStyle(r.Request.Method).Width(9).Render(truncate(r.Request.Method, 8))+
			subtitleStyle.Render(truncate(r.Request.URL, max(m.available()-48, 10))))
	}
	start, end := window(selected, len(lines), max(m.height-11, 5))
	rows = append(rows, strings.Join(lines[start:end], "\n"))
	return m.frame([]hint{{"Enter", "open"}, {"d", "delete"}, {"Esc", "back"}}, rows...)
}
