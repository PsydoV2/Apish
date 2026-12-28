package tui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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

	case projectMsg:
		return m.handleProject(msg), nil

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
		m.confirmed, m.confirm = m.confirm, ""
	}

	switch m.activeView {
	case requestView:
		return updateRequest(m, msg)
	case saveView:
		return updateSave(m, msg)
	case responseView:
		return updateResponse(m, msg)
	case pickView:
		return updatePick(m, msg)
	case historyView:
		return updateHistory(m, msg)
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
	form := m.pane(true).available()
	for _, in := range []*textinput.Model{&m.urlInput, &m.saveInput, &m.auth.token} {
		in.Width = max(form-24, 20)
		in.SetCursor(in.Position()) // recalculates the visible part
	}
	m.histFilter.Width = max(m.available()-6, 20)
	m.pick.filter.Width = m.histFilter.Width

	visible := max(min(m.height-22, 14), 3)
	m.params = m.params.resize(form, visible)
	m.headers = m.headers.resize(form, visible)
	m.bodyKV = m.bodyKV.resize(form, visible)
	m.captures = m.captures.resize(form, visible)
	m.envVars = m.envVars.resize(min(m.available(), 120), visible)

	m.bodyInput.SetWidth(form)
	m.bodyInput.SetHeight(max(min(m.height-30, 40), 5))
	m.response = m.response.resize(m)
	m.hook = m.hook.resize(m)
	return m
}

// viewWorkspace shows request and response, side by side if there is room.
func viewWorkspace(m Model) string {
	left := viewRequest
	if m.activeView == saveView {
		left = viewSave
	}
	switch {
	case m.split():
		return lipgloss.JoinHorizontal(lipgloss.Top, left(m.pane(true)), viewResponse(m.pane(false)))
	case m.activeView == responseView:
		return viewResponse(m)
	}
	return left(m)
}

// View implements tea.Model.
func (m Model) View() string {
	if m.width == 0 {
		return "Loading..."
	}
	switch m.activeView {
	case requestView, saveView, responseView:
		return viewWorkspace(m)
	case pickView:
		return viewPick(m)
	case historyView:
		return viewHistory(m)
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
