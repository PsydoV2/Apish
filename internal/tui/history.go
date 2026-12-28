package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// openHistory shows the list of sent requests. Esc leads back to origin.
func (m Model) openHistory(origin view) (Model, tea.Cmd) {
	m = m.commitEdits()
	m.activeView = historyView
	m.listOrigin = origin
	m.histCursor = 0
	m.histFilter.SetValue("")
	return m, m.histFilter.Focus()
}

// historyMatches returns the indices of the entries matching the filter, newest
// first. Every word has to occur in the method, URL or status.
func (m Model) historyMatches() []int {
	words := strings.Fields(strings.ToLower(m.histFilter.Value()))
	var found []int
next:
	for i := len(m.history.Entries) - 1; i >= 0; i-- {
		e := m.history.Entries[i]
		text := strings.ToLower(e.Method + " " + e.URL + " " + strconv.Itoa(e.Status))
		for _, w := range words {
			if !strings.Contains(text, w) {
				continue next
			}
		}
		found = append(found, i)
	}
	return found
}

func updateHistory(m Model, msg tea.Msg) (Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		matches := m.historyMatches()
		switch key.String() {
		case "esc":
			m.histFilter.Blur()
			return m.leaveList()
		case "up":
			m.histCursor = max(m.histCursor-1, 0)
			return m, nil
		case "down":
			m.histCursor = max(min(m.histCursor+1, len(matches)-1), 0)
			return m, nil
		case "enter":
			if len(matches) == 0 {
				return m, nil
			}
			m.histFilter.Blur()
			m = m.applyEntry(m.history.Entries[matches[m.histCursor]])
			m.saved = savedRef{}
			return m.openRequest(menuView)
		}
		m.histCursor = 0
	}
	var cmd tea.Cmd
	m.histFilter, cmd = m.histFilter.Update(msg)
	return m, cmd
}

// leaveList returns from a list to the screen it was opened from.
func (m Model) leaveList() (Model, tea.Cmd) {
	if m.listOrigin == requestView {
		return m.showRequest()
	}
	m.activeView = m.listOrigin
	return m, nil
}

func viewHistory(m Model) string {
	matches := m.historyMatches()
	rows := []string{
		titleStyle.Render("History") + subtitleStyle.Render(fmt.Sprintf("  %d of %d", len(matches), len(m.history.Entries))),
		"",
		m.histFilter.View(),
		"",
	}
	if len(matches) == 0 {
		rows = append(rows, subtitleStyle.Render("Nothing found."))
	}
	urlWidth := max(m.available()-46, 10)
	start, end := window(m.histCursor, len(matches), max(m.height-14, 3))
	for i := start; i < end; i++ {
		e := m.history.Entries[matches[i]]
		mark, style := "  ", normalItemStyle
		if i == m.histCursor {
			mark, style = cursorStyle.Render("> "), selectedItemStyle
		}
		status, duration := subtitleStyle.Render("–"), ""
		if e.Status > 0 {
			status = statusStyle(e.Status).Render(strconv.Itoa(e.Status))
			duration = formatDuration(e.Duration)
		}
		rows = append(rows, mark+
			lipgloss.NewStyle().Width(10).Render(methodLabel(e.Method))+
			style.Width(urlWidth).Render(truncate(e.URL, urlWidth-2))+
			lipgloss.NewStyle().Width(7).Render(status)+
			subtitleStyle.Width(10).Render(duration)+
			subtitleStyle.Render(formatSent(e.Sent, time.Now())))
	}
	return m.frame([]hint{{"type", "filter"}, {"↑/↓", "select"}, {"Enter", "open"}, {"Esc", "back"}}, rows...)
}

// formatSent shows the time for today and the date for everything else.
func formatSent(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	t = t.Local()
	if t.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return t.Format("15:04")
	}
	return t.Format("Jan 02, 15:04")
}
