package tui

import (
	"bytes"
	"fmt"
	"net"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/config"
)

// probe reports the model after every update, so that the test can wait for it.
type probe struct {
	Model
	seen chan *Model
}

func (p probe) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := p.Model.Update(msg)
	p.Model = next.(Model)
	p.seen <- &p.Model
	return p, cmd
}

// TestProgram runs the real program: it starts the webhook catcher, sends a
// request to it and checks that both sides and the history are correct.
func TestProgram(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	m := newTestModel(t)
	m.hook.portInput.SetValue(fmt.Sprint(port))
	seen := make(chan *Model, 1000)
	p := tea.NewProgram(probe{Model: m, seen: seen}, tea.WithInput(&bytes.Buffer{}), tea.WithOutput(&bytes.Buffer{}))
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()

	send := func(keys ...string) {
		for _, k := range keys {
			p.Send(keyMsg(k))
		}
	}
	wait := func(what string, cond func(Model) bool) {
		t.Helper()
		timeout := time.After(10 * time.Second)
		for {
			select {
			case m := <-seen:
				if cond(*m) {
					return
				}
			case <-timeout:
				t.Fatalf("timeout waiting for %s", what)
			}
		}
	}

	send("j", "j", "j", "enter", "enter")
	wait("server", func(m Model) bool { return m.hook.srv != nil })
	send("esc", "k", "k", "k", "enter")
	send(fmt.Sprintf("localhost:%d/hook", port), "enter")
	var status, captured int
	wait("response and capture", func(m Model) bool {
		status, captured = m.response.resp.StatusCode, len(m.hook.requests)
		return status != 0 && captured != 0
	})
	if status != 200 || captured != 1 {
		t.Errorf("status=%d captured=%d", status, captured)
	}
	send("q", "j", "j", "j", "enter", "s")
	wait("stop", func(m Model) bool { return m.hook.srv == nil })
	p.Quit()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if h, err := config.LoadHistory(); err != nil || len(h.Entries) != 1 {
		t.Errorf("history = %+v, %v", h, err)
	}
}
