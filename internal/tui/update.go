package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := m.update(msg)
	return m.layout(), cmd
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case noticeMsg:
		if msg.text != "" {
			m.notice = notice(msg)
		}
		return m, nil

	case responseMsg:
		return m.handleResponse(msg)

	case webhookStartedMsg, webhookRequestMsg, webhookStoppedMsg:
		return m.handleWebhook(msg)

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		}
		m.notice = notice{}
		if msg.String() != "d" {
			m.deleting = false
		}
	}

	switch m.activeView {
	case requestView:
		return updateRequest(m, msg)
	case saveView:
		return updateSave(m, msg)
	case responseView:
		return updateResponse(m, msg)
	case collectionsView:
		return updateCollections(m, msg)
	case webhookSetupView:
		return updateWebhookSetup(m, msg)
	case webhookLiveView:
		return updateWebhookLive(m, msg)
	case settingsView:
		return updateSettings(m, msg)
	case envListView:
		return updateEnvList(m, msg)
	case envEditView:
		return updateEnvEdit(m, msg)
	default:
		return updateMenu(m, msg)
	}
}

// layout fits the scrollable parts into the window.
func (m Model) layout() Model {
	if m.width == 0 {
		return m
	}
	m.urlInput.Width = max(min(m.available()-10, 100), 20)
	m.urlInput.SetCursor(m.urlInput.Position()) // recalculates the visible part

	kvRows := kvVisible
	if m.compact() {
		kvRows = max(min(m.height-20, kvVisible), 3)
	}
	for _, e := range []*kvEditor{&m.params, &m.headers, &m.bodyKV, &m.envVars} {
		e.visible = kvRows
	}

	m.bodyInput.SetWidth(max(min(m.available()-6, 110), 20))
	bodyHeight := m.height - 34
	if m.compact() {
		bodyHeight = m.height - 20
	}
	m.bodyInput.SetHeight(max(min(bodyHeight, 20), 4))
	m.response = m.response.resize(m)
	m.hook = m.hook.resize(m)
	return m
}

// View implements tea.Model.
func (m Model) View() string {
	if m.width == 0 {
		return "Loading..."
	}
	switch m.activeView {
	case requestView:
		return viewRequest(m)
	case saveView:
		return viewSave(m)
	case responseView:
		return viewResponse(m)
	case collectionsView:
		return viewCollections(m)
	case webhookSetupView:
		return viewWebhookSetup(m)
	case webhookLiveView:
		return viewWebhookLive(m)
	case settingsView:
		return viewSettings(m)
	case envListView:
		return viewEnvList(m)
	case envEditView:
		return viewEnvEdit(m)
	default:
		return viewMenu(m)
	}
}
