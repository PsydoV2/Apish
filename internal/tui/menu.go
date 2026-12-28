package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	menuRequest = iota
	menuHistory
	menuCollections
	menuWebhook
	menuEnvs
	menuSettings
	menuItems
)

func updateMenu(m Model, msg tea.Msg) (Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "q":
		return m, tea.Quit
	case "up", "k":
		m.menuCursor = max(m.menuCursor-1, 0)
	case "down", "j":
		m.menuCursor = min(m.menuCursor+1, menuItems-1)
	case "enter":
		switch m.menuCursor {
		case menuRequest:
			return m.openRequest(menuView)
		case menuHistory:
			return m.openHistory(menuView)
		case menuCollections:
			m.activeView = collectionsView
			return m, loadProjectCmd
		case menuWebhook:
			return m.openWebhook()
		case menuEnvs:
			return m.openEnvs(menuView), nil
		case menuSettings:
			m.activeView = settingsView
		}
	}
	return m, nil
}

func viewMenu(m Model) string {
	entry := m.spec().entry()
	request := "Build and send a request"
	if !isEmpty(entry) {
		request = "Continue with " + entry.Method + " " + entry.URL
	}
	hook := "Capture and replay incoming requests"
	if m.hook.srv != nil {
		hook = fmt.Sprintf("● running on :%d, %d captured", m.hook.port, len(m.hook.requests))
	}
	env := "Variables for hosts, tokens and the like"
	if name := m.envs.ActiveName(); name != "" {
		env = "Active: " + name
	}
	items := [menuItems][2]string{
		menuRequest:     {"API Request", request},
		menuHistory:     {"History", fmt.Sprintf("%d sent requests", len(m.history.Entries))},
		menuCollections: {"Collections", fmt.Sprintf("%d saved requests", m.savedCount())},
		menuWebhook:     {"Webhook Catcher", hook},
		menuEnvs:        {"Environments", env},
		menuSettings:    {"Settings", "Timeout, history size, theme, network access"},
	}

	rows := []string{appHeader() + subtitleStyle.Render("  "+m.version), "", ""}
	for i, item := range items {
		mark, label := "    ", normalItemStyle.Render(item[0])
		if i == m.menuCursor {
			mark, label = "  "+cursorStyle.Render("▸ "), selectedItemStyle.Render(item[0])
		}
		desc := subtitleStyle
		if i == menuWebhook && m.hook.srv != nil {
			desc = successStyle
		}
		rows = append(rows, mark+label, "    "+desc.Render(truncate(item[1], m.available()-4)), gap)
	}
	return m.frame([]hint{{"j/k", "navigate"}, {"Enter", "select"}, {"q", "quit"}}, rows...)
}
