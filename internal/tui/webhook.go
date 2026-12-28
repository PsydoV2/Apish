package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PsydoV2/Apish/internal/config"
	"github.com/PsydoV2/Apish/internal/webhook"
)

// maxWebhookRequests is the number of captured requests kept in memory.
const maxWebhookRequests = 500

// notReplayed lists headers that belong to the original connection.
var notReplayed = []string{"Accept-Encoding", "Connection", "Content-Length", "Host"}

type hookState struct {
	portInput   textinput.Model
	targetInput textinput.Model // base URL for replays
	onTarget    bool

	starting bool
	srv      *webhook.Server // nil = not running
	port     int
	requests []webhook.Request // newest first
	cursor   int
	detail   bool
	current  webhook.Request // shown in the detail view
	vp       viewport.Model
}

func newHookState() hookState {
	port := newInput("8080", 10)
	port.SetValue("8080")
	port.CharLimit = 5
	target := newInput("http://localhost:3000", 50)
	target.SetValue("http://localhost:3000")
	return hookState{portInput: port, targetInput: target, vp: viewport.New(0, 0)}
}

func (h hookState) resize(m Model) hookState {
	if m.activeView != webhookLiveView || !h.detail {
		return h
	}
	m.hook.vp.Height = 1
	h.vp.Width = m.available()
	h.vp.Height = max(m.height-m.naturalHeight(viewWebhookLive)+1, 3)
	h.vp.SetYOffset(h.vp.YOffset)
	return h
}

// openWebhook shows the running server, or the setup if there is none.
func (m Model) openWebhook() (Model, tea.Cmd) {
	if m.hook.srv != nil {
		m.activeView = webhookLiveView
		return m, nil
	}
	m.activeView = webhookSetupView
	m.hook.onTarget = false
	m.hook.targetInput.Blur()
	return m, m.hook.portInput.Focus()
}

// handleWebhook handles the messages of the server, whatever screen is shown.
func (m Model) handleWebhook(msg tea.Msg) (Model, tea.Cmd) {
	h := &m.hook
	switch msg := msg.(type) {
	case webhookStartedMsg:
		if !h.starting {
			if msg.srv != nil {
				return m, closeWebhookCmd(msg.srv) // canceled in the meantime
			}
			return m, nil
		}
		h.starting = false
		if msg.err != nil {
			return m.withError(msg.err), nil
		}
		h.srv, h.requests, h.cursor, h.detail = msg.srv, nil, 0, false
		h.portInput.Blur()
		h.targetInput.Blur()
		m.activeView = webhookLiveView
		return m, nextWebhookCmd(msg.srv)

	case webhookRequestMsg:
		if msg.srv != h.srv {
			return m, nil
		}
		h.requests = append([]webhook.Request{msg.req}, h.requests...)
		if len(h.requests) > maxWebhookRequests {
			h.requests = h.requests[:maxWebhookRequests]
		}
		// Keep the selection on the same request, unless it follows the newest.
		if h.cursor > 0 || h.detail {
			h.cursor = min(h.cursor+1, len(h.requests)-1)
		}
		return m, nextWebhookCmd(msg.srv)

	case webhookStoppedMsg:
		if msg.srv != h.srv {
			return m, nil
		}
		h.srv = nil
		if m.activeView == webhookLiveView {
			m.activeView = menuView
		}
		if msg.err != nil {
			return m.withError(fmt.Errorf("webhook server stopped: %w", msg.err)), nil
		}
	}
	return m, nil
}

func updateWebhookSetup(m Model, msg tea.Msg) (Model, tea.Cmd) {
	h := &m.hook
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc":
			h.starting = false
			h.portInput.Blur()
			h.targetInput.Blur()
			m.activeView = menuView
			return m, nil
		case "tab", "shift+tab", "up", "down":
			h.onTarget = !h.onTarget
			if h.onTarget {
				h.portInput.Blur()
				return m, h.targetInput.Focus()
			}
			h.targetInput.Blur()
			return m, h.portInput.Focus()
		case "enter":
			if h.starting {
				return m, nil
			}
			port, err := strconv.Atoi(strings.TrimSpace(h.portInput.Value()))
			if err != nil || port < 1 || port > 65535 {
				return m.withError(errors.New("port must be a number from 1 to 65535")), nil
			}
			h.port, h.starting = port, true
			return m, listenCmd(m.settings.WebhookHost(), port)
		}
	}
	var cmd tea.Cmd
	if h.onTarget {
		h.targetInput, cmd = h.targetInput.Update(msg)
	} else {
		h.portInput, cmd = h.portInput.Update(msg)
	}
	return m, cmd
}

func updateWebhookLive(m Model, msg tea.Msg) (Model, tea.Cmd) {
	h := &m.hook
	key, isKey := msg.(tea.KeyMsg)

	if h.detail {
		if isKey {
			switch key.String() {
			case "r":
				return m.replay(h.current)
			case "esc", "q":
				h.detail = false
				return m, nil
			}
		}
		var cmd tea.Cmd
		h.vp, cmd = h.vp.Update(msg)
		return m, cmd
	}
	if !isKey {
		return m, nil
	}

	switch key.String() {
	case "up", "k":
		h.cursor = max(h.cursor-1, 0)
	case "down", "j":
		h.cursor = max(min(h.cursor+1, len(h.requests)-1), 0)
	case "enter":
		if len(h.requests) > 0 {
			h.current, h.detail = h.requests[h.cursor], true
			h.vp.SetContent(webhookDetail(h.current))
			h.vp.GotoTop()
		}
	case "r":
		if len(h.requests) > 0 {
			return m.replay(h.requests[h.cursor])
		}
	case "s":
		srv := h.srv
		h.srv = nil
		m.activeView = menuView
		if srv != nil {
			return m, closeWebhookCmd(srv)
		}
	case "esc", "q":
		m.activeView = menuView
	}
	return m, nil
}

// replay puts a captured request into the request form.
func (m Model) replay(req webhook.Request) (Model, tea.Cmd) {
	i := slices.Index(methods, req.Method)
	if i < 0 || req.Body != "" && !hasBody(req.Method) {
		return m.withError(fmt.Errorf("%s request cannot be replayed", req.Method)), nil
	}
	var headers []kvPair
	for k, vals := range req.Headers {
		if !slices.Contains(notReplayed, k) {
			for _, v := range vals {
				headers = append(headers, kvPair{Key: k, Value: v})
			}
		}
	}
	slices.SortStableFunc(headers, func(a, b kvPair) int { return strings.Compare(a.Key, b.Key) })

	base := strings.TrimRight(strings.TrimSpace(m.hook.targetInput.Value()), "/")
	m = m.applyEntry(config.HistoryEntry{URL: base + req.Path, Method: req.Method, Headers: headers})
	if req.Body != "" {
		// Raw, because signatures are calculated over the exact bytes.
		m = m.setRawBody(req.Body)
	}
	m.auth = m.auth.withSpec(authSpec{})
	m.saved = savedRef{}
	return m.openRequest(webhookLiveView)
}

func viewWebhookSetup(m Model) string {
	h := m.hook
	scope := "Only reachable from this machine, see Settings."
	if m.settings.WebhookPublic {
		scope = "Reachable from the network, see Settings."
	}
	status := ""
	if h.starting {
		status = loadingStyle.Render("⋯  Starting")
	}
	return m.frame([]hint{{"Enter", "start"}, {"Tab", "switch field"}, {"Esc", "back"}},
		appHeader(),
		"",
		titleStyle.Render("Webhook Catcher"),
		"",
		subtitleStyle.Render("Start a local HTTP server and capture incoming requests."),
		subtitleStyle.Render(scope),
		"",
		labelStyle.Width(14).Render("Port")+h.portInput.View(),
		"",
		labelStyle.Width(14).Render("Replay to")+h.targetInput.View(),
		"",
		status,
	)
}

func viewWebhookLive(m Model) string {
	h := m.hook
	if h.detail {
		more := " "
		if !h.vp.AtBottom() {
			more = subtitleStyle.Render("▼  scroll for more")
		}
		return m.frame([]hint{{"j/k", "scroll"}, {"r", "replay"}, {"Esc", "back"}},
			methodLabel(h.current.Method)+"  "+normalItemStyle.Render(truncate(h.current.Path, m.available()-22))+
				"  "+subtitleStyle.Render(h.current.Time.Format("15:04:05")),
			"",
			h.vp.View(),
			more,
		)
	}

	title := titleStyle.Render("Webhook Catcher") + subtitleStyle.Render(fmt.Sprintf("  :%d  %d captured", h.port, len(h.requests)))
	rows := []string{title, ""}
	if len(h.requests) == 0 {
		rows = append(rows, subtitleStyle.Render(fmt.Sprintf("Waiting for requests on http://localhost:%d ...", h.port)))
	} else {
		pathWidth := max(m.available()-24, 10)
		rows = append(rows,
			labelStyle.Render("  "+fmt.Sprintf("%-10s%-*s%s", "METHOD", pathWidth, "PATH", "TIME")),
			divider(m.available()),
		)
		start, end := window(h.cursor, len(h.requests), m.listRows())
		for i := start; i < end; i++ {
			req := h.requests[i]
			mark, style := "  ", normalItemStyle
			if i == h.cursor {
				mark, style = cursorStyle.Render("> "), selectedItemStyle
			}
			rows = append(rows, mark+
				lipgloss.NewStyle().Width(10).Render(methodLabel(truncate(req.Method, 9)))+
				style.Width(pathWidth).Render(truncate(req.Path, pathWidth-2))+
				subtitleStyle.Render(req.Time.Format("15:04:05")))
		}
	}
	rows = append(rows, "")
	return m.frame([]hint{{"j/k", "navigate"}, {"Enter", "detail"}, {"r", "replay"}, {"s", "stop"}, {"Esc", "keep running"}}, rows...)
}

func webhookDetail(req webhook.Request) string {
	lines := append([]string{labelStyle.Render("Headers"), ""}, headerLines(req.Headers)...)
	if req.Body != "" {
		lines = append(lines, "", labelStyle.Render("Body"), "")
		lines = append(lines, renderBody(req.Body, req.Headers.Get("Content-Type")).styled...)
	}
	return strings.Join(lines, "\n")
}
