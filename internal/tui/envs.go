package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/config"
)

// openEnvs shows the environments with the active one selected.
func (m Model) openEnvs(origin view) Model {
	m.activeView = envListView
	m.listOrigin = origin
	m.envCursor = max(m.envs.Active, 0)
	return m
}

func updateEnvList(m Model, msg tea.Msg) (Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	n := len(m.envs.Envs)
	switch key.String() {
	case "esc", "q":
		return m.leaveList()
	case "up", "k":
		m.envCursor = max(m.envCursor-1, 0)
	case "down", "j":
		m.envCursor = max(min(m.envCursor+1, n-1), 0)
	case "enter", " ":
		if n == 0 {
			return m, nil
		}
		if m.envs.Active == m.envCursor {
			m.envs.Active = -1
		} else {
			m.envs.Active = m.envCursor
		}
		cmd := saveCmd(config.EnvsWriter(m.envs))
		if m.listOrigin == requestView {
			var focus tea.Cmd
			m, focus = m.leaveList()
			return m, tea.Batch(cmd, focus)
		}
		return m, cmd
	case "e":
		if n > 0 {
			return m.editEnv(m.envCursor, m.envs.Envs[m.envCursor])
		}
	case "n":
		return m.editEnv(n, config.Environment{Name: "new-env"})
	case "d":
		if n == 0 {
			return m, nil
		}
		name := m.envs.Envs[m.envCursor].Name
		var ok bool
		if m, ok = m.ask("delete "+name, "press d again to delete "+name); !ok {
			return m, nil
		}
		m.envs = m.envs.Delete(m.envCursor)
		m.envCursor = max(min(m.envCursor, n-2), 0)
		return m, saveCmd(config.EnvsWriter(m.envs))
	}
	return m, nil
}

// editEnv opens the editor for environment i, which may be a new one.
func (m Model) editEnv(i int, env config.Environment) (Model, tea.Cmd) {
	m.activeView = envEditView
	m.envEditIdx = i
	m.envNameInput.SetValue(env.Name)
	m.envNameInput.CursorEnd()
	pairs := make([]kvPair, len(env.Vars))
	for j, v := range env.Vars {
		pairs[j] = kvPair(v)
	}
	m.envVars = m.envVars.withPairs(pairs)
	m.envOnName = true
	return m, m.envNameInput.Focus()
}

func updateEnvEdit(m Model, msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	key, isKey := msg.(tea.KeyMsg)
	if isKey && key.String() == "ctrl+s" {
		return m.saveEnv()
	}

	if m.envOnName {
		if isKey {
			switch key.String() {
			case "esc":
				return m.saveEnv()
			case "tab", "enter", "down":
				m.envOnName = false
				m.envNameInput.Blur()
				return m, nil
			}
		}
		m.envNameInput, cmd = m.envNameInput.Update(msg)
		return m, cmd
	}

	var handled bool
	if m.envVars, cmd, handled = m.envVars.update(msg); handled || !isKey {
		return m, cmd
	}
	switch key.String() {
	case "esc":
		return m.saveEnv()
	case "tab", "shift+tab", "e":
		m.envOnName = true
		return m, m.envNameInput.Focus()
	}
	return m, nil
}

func (m Model) saveEnv() (Model, tea.Cmd) {
	m.envVars = m.envVars.commit()
	env := config.Environment{Name: strings.TrimSpace(m.envNameInput.Value()), Vars: []config.EnvVar{}}
	if env.Name == "" {
		env.Name = "unnamed"
	}
	for _, p := range m.envVars.pairs {
		if key := strings.TrimSpace(p.Key); key != "" {
			env.Vars = append(env.Vars, config.EnvVar{Key: key, Value: p.Value})
		}
	}
	m.envs = m.envs.Set(m.envEditIdx, env)
	m.envCursor = m.envEditIdx
	m.envNameInput.Blur()
	m.activeView = envListView
	return m, saveCmd(config.EnvsWriter(m.envs))
}

func viewEnvList(m Model) string {
	rows := []string{appHeader(), "", titleStyle.Render("Environments"), ""}
	if len(m.envs.Envs) == 0 {
		rows = append(rows, subtitleStyle.Render("No environments yet."))
	} else {
		rows = append(rows, labelStyle.Width(32).Render("  NAME")+labelStyle.Render("VARIABLES"), divider(44))
	}
	start, end := window(m.envCursor, len(m.envs.Envs), m.listRows())
	for i := start; i < end; i++ {
		env := m.envs.Envs[i]
		mark, style := "  ", normalItemStyle
		if i == m.envCursor {
			mark, style = cursorStyle.Render("> "), selectedItemStyle
		}
		row := mark + style.Width(30).Render(truncate(env.Name, 28)) + subtitleStyle.Render(fmt.Sprintf("%-4d", len(env.Vars)))
		if i == m.envs.Active {
			row += successStyle.Render("✓ active")
		}
		rows = append(rows, row)
	}
	rows = append(rows, "")
	return m.frame([]hint{{"Enter", "(de)activate"}, {"e", "edit"}, {"n", "new"}, {"d", "delete"}, {"Esc", "back"}}, rows...)
}

func viewEnvEdit(m Model) string {
	name := labelStyle.Render("Name")
	hints := []hint{{"Tab", "variables"}, {"Esc", "save & back"}}
	vars := collapsedSection("Variables", m.envVars.summary())
	if m.envOnName {
		name = expandedSectionHeader("Name")
	} else {
		vars = expandedSectionHeader("Variables") + "\n" + m.envVars.view()
		hints = m.envVars.hints()
		if !m.envVars.editing {
			hints = append(hints, hint{"e", "name"}, hint{"Esc", "save & back"})
		}
	}
	return m.frame(hints, appHeader(), "", titleStyle.Render("Edit Environment"), "",
		name, "  "+m.envNameInput.View(), "", vars, "")
}
