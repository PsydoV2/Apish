package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

const (
	horizontalOverhead = 12 // padding and border around the panel content
	compactHeight      = 46 // below this terminal height the layout is condensed
)

// hint is a key with its description, shown at the bottom of a screen.
type hint struct{ key, desc string }

// notice is a message shown until the next key press.
type notice struct {
	text  string
	isErr bool
}

func (m Model) compact() bool { return m.height < compactHeight }

// available is the width usable inside the panel.
func (m Model) available() int { return max(m.width-horizontalOverhead, 20) }

// frame renders a screen: rows, notice and key hints inside the panel.
func (m Model) frame(hints []hint, rows ...string) string {
	width := m.available()
	note := " "
	if m.notice.text != "" {
		style, mark := successStyle, "✓ "
		if m.notice.isErr {
			style, mark = errorStyle, "✗ "
		}
		note = style.Render(truncate(mark+strings.Join(strings.Fields(m.notice.text), " "), width))
	}
	rows = append(slices.Clone(rows), note, divider(width), m.keyBar(hints))

	app, panel := appStyle, panelStyle
	if m.compact() {
		app, panel = app.Padding(0, 2), panel.Padding(0, 3)
		rows = slices.DeleteFunc(rows, func(r string) bool { return r == "" })
	}
	return app.Render(panel.Render(lipgloss.JoinVertical(lipgloss.Left, rows...)))
}

func (m Model) keyBar(hints []hint) string {
	var lines []string
	var row []string
	rowWidth := 0
	for _, h := range hints {
		s := lipgloss.JoinHorizontal(lipgloss.Center, keyStyle.Render(h.key), " ", subtitleStyle.Render(h.desc), "   ")
		if m.compact() {
			s = selectedItemStyle.Render(h.key) + " " + subtitleStyle.Render(h.desc) + "   "
		}
		w := lipgloss.Width(s)
		if rowWidth+w > m.available() && len(row) > 0 {
			lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Center, row...))
			row, rowWidth = nil, 0
		}
		row = append(row, s)
		rowWidth += w
	}
	lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Center, row...))
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// listRows is the number of list entries that fit on a screen.
func (m Model) listRows() int {
	if m.compact() {
		return max(m.height-12, 3)
	}
	return m.height - 22
}

func appHeader() string {
	return titleStyle.Render("apish") + subtitleStyle.Render("  ·  Terminal API Client")
}

func divider(width int) string {
	return subtitleStyle.Render(strings.Repeat("─", max(width, 0)))
}

// envBadge shows the active environment, or nothing.
func (m Model) envBadge() string {
	if name := m.envs.ActiveName(); name != "" {
		if m.compact() {
			return successStyle.Render("ENV " + name)
		}
		return envBadgeStyle.Render("ENV  " + name)
	}
	return ""
}

// window returns the range of size entries around cursor.
func window(cursor, total, size int) (start, end int) {
	if total <= size {
		return 0, total
	}
	start = min(max(cursor-size/2, 0), total-size)
	return start, start + size
}

func position(cursor, total int) string {
	return subtitleStyle.Render(fmt.Sprintf("%d of %d", cursor+1, total))
}

// truncate shortens s to at most n characters.
func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:max(n-1, 0)]) + "…"
}

func formatDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}

func formatSize(n int) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
}
