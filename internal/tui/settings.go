package tui

import (
	"fmt"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/config"
)

// setting is a row of the settings screen.
type setting struct {
	label string
	value func(s config.Settings) string
	step  func(s *config.Settings, dir int)
}

var settingRows = []setting{
	{
		"Request timeout",
		func(s config.Settings) string { return fmt.Sprintf("%d s", s.TimeoutSeconds) },
		func(s *config.Settings, dir int) {
			s.TimeoutSeconds = stepValue([]int{5, 10, 15, 30, 60, 120, 300}, s.TimeoutSeconds, dir)
		},
	},
	{
		"History size",
		func(s config.Settings) string { return fmt.Sprintf("%d requests", s.HistorySize) },
		func(s *config.Settings, dir int) {
			s.HistorySize = stepValue([]int{25, 50, 100, 250, 500, 1000}, s.HistorySize, dir)
		},
	},
	{
		"Theme",
		func(s config.Settings) string { return s.Theme },
		func(s *config.Settings, dir int) {
			themes := []string{config.ThemeAuto, config.ThemeDark, config.ThemeLight}
			s.Theme = themes[(slices.Index(themes, s.Theme)+dir+len(themes))%len(themes)]
		},
	},
	{
		"Webhook reachable from",
		func(s config.Settings) string {
			if s.WebhookPublic {
				return "network"
			}
			return "this machine only"
		},
		func(s *config.Settings, _ int) { s.WebhookPublic = !s.WebhookPublic },
	},
}

// stepValue returns the neighbor of cur in values, which may lack cur itself.
func stepValue(values []int, cur, dir int) int {
	i, found := slices.BinarySearch(values, cur)
	if dir < 0 || found {
		i += dir
	}
	return values[max(min(i, len(values)-1), 0)]
}

func updateSettings(m Model, msg tea.Msg) (Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	dir := 0
	switch key.String() {
	case "esc", "q":
		m.activeView = menuView
	case "up", "k":
		m.settingsCursor = max(m.settingsCursor-1, 0)
	case "down", "j":
		m.settingsCursor = min(m.settingsCursor+1, len(settingRows)-1)
	case "left", "h":
		dir = -1
	case "right", "l", "enter", " ":
		dir = 1
	}
	if dir == 0 {
		return m, nil
	}
	settingRows[m.settingsCursor].step(&m.settings, dir)
	applyTheme(m.settings.Theme)
	return m, saveCmd(config.SettingsWriter(m.settings))
}

func viewSettings(m Model) string {
	rows := []string{appHeader(), "", titleStyle.Render("Settings"), ""}
	for i, s := range settingRows {
		mark, style := "  ", normalItemStyle
		value := s.value(m.settings)
		if i == m.settingsCursor {
			mark, style = cursorStyle.Render("> "), selectedItemStyle
			value = "‹ " + value + " ›"
		}
		rows = append(rows, mark+labelStyle.Width(26).Render(s.label)+style.Render(value), "")
	}
	rows = append(rows, "")
	return m.frame([]hint{{"j/k", "navigate"}, {"←/→", "change"}, {"Esc", "back"}}, rows...)
}
