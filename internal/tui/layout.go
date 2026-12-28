package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

const (
	horizontalOverhead = 10  // margin, border and padding around the panel content
	splitWidth         = 140 // from this width on, request and response are side by side
	paddingHeight      = 30  // from this height on, the panel has vertical padding

	// gap is an empty row between sections. If the content does not fit, first
	// all gaps are dropped and then all other empty rows.
	gap = "\x00gap"
)

// hint is a key with its description, shown at the bottom of a screen.
type hint struct{ key, desc string }

// notice is a message shown until the next key press.
type notice struct {
	text  string
	isErr bool
}

// available is the width usable inside the panel.
func (m Model) available() int { return max(m.width-horizontalOverhead, 20) }

// split reports whether request and response are shown side by side.
func (m Model) split() bool { return m.width >= splitWidth }

// pane returns the model for rendering the request (left) or the response.
func (m Model) pane(left bool) Model {
	if !m.split() {
		return m
	}
	leftWidth := m.width * 47 / 100
	if left {
		m.width = leftWidth
	} else {
		m.width -= leftWidth
	}
	m.inSplit = true
	m.unfocused = left == (m.activeView == responseView)
	return m
}

// frame renders a screen that fills the window: rows at the top, notice and key
// hints at the bottom.
func (m Model) frame(hints []hint, rows ...string) string {
	width := m.available()
	padding := 0
	if m.height >= paddingHeight {
		padding = 1
	}
	note, keys := " ", " "
	if !m.unfocused {
		note, keys = m.noticeLine(), m.keyBar(hints)
	}
	footer := lipgloss.JoinVertical(lipgloss.Left, note, divider(width), keys)

	space := m.height - 2 - 2*padding - lipgloss.Height(footer)
	if m.natural {
		space = 1 << 20
	}
	body := fitRows(rows, space)
	if missing := space - lipgloss.Height(body); missing > 0 && !m.natural {
		body += strings.Repeat("\n", missing)
	}
	panel := panelStyle
	if m.inSplit && !m.unfocused {
		panel = panel.BorderForeground(colorPrimary)
	}
	content := lipgloss.NewStyle().MaxWidth(width).Render(lipgloss.JoinVertical(lipgloss.Left, body, footer))
	return panel.Padding(padding, 3).Width(width + 6).Render(content)
}

// fitRows joins the rows and drops empty ones if there is not enough space.
func fitRows(rows []string, space int) string {
	without := func(drop string) {
		rows = slices.DeleteFunc(slices.Clone(rows), func(r string) bool { return r == drop })
	}
	join := func() string {
		return strings.ReplaceAll(lipgloss.JoinVertical(lipgloss.Left, rows...), gap, strings.Repeat(" ", len(gap)-1))
	}
	if lipgloss.Height(join()) > space {
		without(gap)
	}
	if lipgloss.Height(join()) > space {
		without("")
	}
	return join()
}

// naturalHeight is the height of a screen without filling the window.
func (m Model) naturalHeight(view func(Model) string) int {
	m.natural = true
	return lipgloss.Height(view(m))
}

func (m Model) noticeLine() string {
	if m.notice.text == "" {
		return " "
	}
	style, mark := successStyle, "✓ "
	if m.notice.isErr {
		style, mark = errorStyle, "✗ "
	}
	return style.Render(truncate(mark+strings.Join(strings.Fields(m.notice.text), " "), m.available()))
}

func (m Model) keyBar(hints []hint) string {
	var lines []string
	line, lineWidth := "", 0
	for _, h := range hints {
		s := selectedItemStyle.Render(h.key) + " " + subtitleStyle.Render(h.desc)
		w := lipgloss.Width(s)
		switch {
		case line == "":
			line, lineWidth = s, w
		case lineWidth+4+w > m.available():
			lines = append(lines, line)
			line, lineWidth = s, w
		default:
			line += "    " + s
			lineWidth += 4 + w
		}
	}
	return strings.Join(append(lines, line), "\n")
}

// listRows is the number of list entries that fit on a screen.
func (m Model) listRows() int { return max(m.height-17, 3) }

func appHeader() string {
	return titleStyle.Render("apish") + subtitleStyle.Render("  ·  Terminal API Client")
}

func divider(width int) string {
	return subtitleStyle.Render(strings.Repeat("─", max(width, 0)))
}

// envBadge shows the active environment, or nothing.
func (m Model) envBadge() string {
	if name := m.envs.ActiveName(); name != "" {
		return envBadgeStyle.Render("ENV " + truncate(name, 24))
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

// truncate shortens s to at most n characters for display. Control characters are
// removed, because s may come from a response or from a file in a repository.
func truncate(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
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
