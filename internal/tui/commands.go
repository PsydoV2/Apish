package tui

import (
	"context"
	"fmt"
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/httpclient"
	"github.com/PsydoV2/Apish/internal/webhook"
)

// responseMsg is the result of the request with the given id.
type responseMsg struct {
	id   int
	resp httpclient.Response
	body renderedBody
	err  error
}

func sendCmd(ctx context.Context, id int, req httpclient.Request, timeout time.Duration) tea.Cmd {
	return func() tea.Msg {
		resp, err := httpclient.Do(ctx, req, timeout)
		if err != nil {
			return responseMsg{id: id, err: err}
		}
		// Highlighting a large body takes a while, so it is done here as well.
		return responseMsg{id: id, resp: resp, body: renderBody(resp.Body, resp.ContentType)}
	}
}

// noticeMsg shows a notice. An empty one is ignored.
type noticeMsg notice

// saveCmd runs a writer from the config package; only failures are reported.
func saveCmd(write func() error) tea.Cmd {
	return func() tea.Msg {
		if err := write(); err != nil {
			return noticeMsg{text: err.Error(), isErr: true}
		}
		return noticeMsg{}
	}
}

func copyCmd(text, what string) tea.Cmd {
	return func() tea.Msg {
		if err := clipboard.WriteAll(text); err != nil {
			return noticeMsg{text: fmt.Sprintf("failed to copy %s: %v", what, err), isErr: true}
		}
		return noticeMsg{text: what + " copied"}
	}
}

type (
	webhookStartedMsg struct {
		srv *webhook.Server
		err error
	}
	webhookRequestMsg struct {
		srv *webhook.Server
		req webhook.Request
	}
	webhookStoppedMsg struct {
		srv *webhook.Server
		err error
	}
)

func listenCmd(host string, port int) tea.Cmd {
	return func() tea.Msg {
		srv, err := webhook.Listen(host, port)
		return webhookStartedMsg{srv: srv, err: err}
	}
}

// nextWebhookCmd waits for a single request and has to be issued again after each.
func nextWebhookCmd(srv *webhook.Server) tea.Cmd {
	return func() tea.Msg {
		req, ok, err := srv.Next()
		if !ok {
			return webhookStoppedMsg{srv: srv, err: err}
		}
		return webhookRequestMsg{srv: srv, req: req}
	}
}

func closeWebhookCmd(srv *webhook.Server) tea.Cmd {
	return func() tea.Msg {
		if err := srv.Close(); err != nil {
			return noticeMsg{text: err.Error(), isErr: true}
		}
		return noticeMsg{}
	}
}
