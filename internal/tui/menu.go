package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	menuRequest = iota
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
			return m.newRequest()
		case menuCollections:
			m.activeView = collectionsView
		case menuWebhook:
			return m.openWebhook()
		case menuEnvs:
			m.activeView = envListView
		case menuSettings:
			m.activeView = settingsView
		}
	}
	return m, nil
}

func viewMenu(m Model) string {
	labels := [menuItems]string{"Send API Request", "Collections", "Webhook Catcher", "Environments", "Settings"}
	if n := len(m.collections.Requests); n > 0 {
		labels[menuCollections] += fmt.Sprintf("  (%d)", n)
	}
	rows := []string{appHeader() + subtitleStyle.Render("  "+m.version), "", m.envBadge(), ""}
	for i, label := range labels {
		row := "   " + normalItemStyle.Render(label)
		if i == m.menuCursor {
			row = cursorStyle.Render("▸") + "  " + selectedItemStyle.Render(label)
		}
		if i == menuWebhook && m.hook.srv != nil {
			row += successStyle.Render(fmt.Sprintf("  ● running on :%d, %d captured", m.hook.port, len(m.hook.requests)))
		}
		rows = append(rows, row)
	}
	rows = append(rows, "")
	return m.frame([]hint{{"j/k", "navigate"}, {"Enter", "select"}, {"q", "quit"}}, rows...)
}
