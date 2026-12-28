package tui

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PsydoV2/Apish/internal/config"
	"github.com/PsydoV2/Apish/internal/httpclient"
)

func respond(m Model, status int, body string) Model {
	return step(m, responseMsg{id: m.reqID, resp: httpclient.Response{StatusCode: status, Body: body, Headers: http.Header{"X-Id": {"7"}}}})
}

func TestCaptureFromResponse(t *testing.T) {
	m := newTestModel(t)
	m.envs = config.Environments{Active: 0, Envs: []config.Environment{{Name: "staging"}}}
	m = respond(press(m, "enter", "x.test/login", "ctrl+s"), 200, `{"data":{"access_token":"abc"},"n":1}`)
	m = press(m, "v", "token", "enter")
	if got := m.pick.name.Value(); got != "access_token" {
		t.Errorf("suggested name = %q", got)
	}
	m = press(m, "enter")
	if m.activeView != responseView || m.envs.VarMap()["access_token"] != "abc" {
		t.Fatalf("view=%v vars=%v notice=%q", m.activeView, m.envs.VarMap(), m.notice.text)
	}
	if len(m.captures.pairs) != 1 || m.captures.pairs[0] != (kvPair{Key: "access_token", Value: "data.access_token"}) {
		t.Errorf("rules = %v", m.captures.pairs)
	}

	// The rule applies whenever the request is sent, but not to failed ones.
	if m = respond(press(m, "r"), 200, `{"data":{"access_token":"new"}}`); m.envs.VarMap()["access_token"] != "new" {
		t.Errorf("vars = %v", m.envs.VarMap())
	}
	if m = respond(press(m, "r"), 401, `{"data":{"access_token":"bad"}}`); m.envs.VarMap()["access_token"] != "new" {
		t.Error("captured from a failed response")
	}
	if m = respond(press(m, "r"), 200, `{}`); !m.notice.isErr || m.envs.VarMap()["access_token"] != "new" {
		t.Errorf("notice=%q vars=%v", m.notice.text, m.envs.VarMap())
	}
}

func TestCaptureWithoutEnvironment(t *testing.T) {
	m := press(newTestModel(t), "enter", "x.test", "shift+tab", "n", "id", "tab", "header:X-Id", "ctrl+s")
	if m = respond(m, 201, "plain"); m.vars()["id"] != "7" || !strings.Contains(m.notice.text, "until apish exits") {
		t.Errorf("vars=%v notice=%q", m.vars(), m.notice.text)
	}
	m = press(m, "e", "ctrl+n", "x.test/{{id}}", "ctrl+s")
	if m.sent.URL != "https://x.test/7" {
		t.Errorf("sent %q", m.sent.URL)
	}
}

func TestCaptureDoesNotChangeOtherRequest(t *testing.T) {
	m := respond(press(newTestModel(t), "enter", "x.test/a", "ctrl+s"), 200, `{"id":1}`)
	m = press(m, "e", "/other", "ctrl+g", "v", "enter", "enter")
	if len(m.captures.pairs) != 0 || m.vars()["id"] != "1" {
		t.Errorf("rules=%v vars=%v", m.captures.pairs, m.vars())
	}
}

func TestSaveToProject(t *testing.T) {
	m := newTestModel(t)
	dir := t.TempDir()
	t.Chdir(dir)
	m.project = config.Project{Dir: filepath.Join(dir, config.ProjectDir)}

	m = press(m, "enter", "x.test/login?api_key=1", "f2", "tab", "tab", "tab", "tab", "n", "password", "tab", "hunter2", "enter", "ctrl+o", "auth/login", "tab")
	next, cmd := m.saveRequest()
	if cmd != nil || !strings.Contains(next.notice.text, "api_key") || !strings.Contains(next.notice.text, "password") {
		t.Fatalf("no warning about secrets: %q", next.notice.text)
	}
	if m = press(m, "enter", "enter"); len(m.project.Requests) != 1 || len(m.collections.Requests) != 0 || !m.saved.inProject {
		t.Fatalf("project=%+v personal=%+v", m.project.Requests, m.collections.Requests)
	}

	// Personal and project requests of the same name are separate.
	m = press(m, "ctrl+o", "tab", "enter")
	if len(m.collections.Requests) != 1 || m.savedCount() != 2 {
		t.Fatalf("personal=%+v, notice %q", m.collections.Requests, m.notice.text)
	}
	m.activeView, m.collCursor = collectionsView, 1
	if m = press(m, "d", "d"); len(m.collections.Requests) != 0 || len(m.project.Requests) != 1 {
		t.Error("deleted the wrong one")
	}
}

func TestLiteralSecrets(t *testing.T) {
	for want, e := range map[string]config.HistoryEntry{
		"":                     {URL: "{{host}}/a@b?token={{t}}&q=1", Headers: []kvPair{{Key: "Authorization", Value: "Bearer {{t}}"}}},
		"Cookie,X-Api-Key":     {Headers: []kvPair{{Key: "Cookie", Value: "a"}, {Key: "X-Api-Key", Value: "b"}, {Key: "Accept", Value: "c"}}},
		"the login in the URL": {URL: "https://me:pw@x.test/"},
	} {
		if got := strings.Join(literalSecrets(e), ","); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestCollectionsAreReadAgain(t *testing.T) {
	m := newTestModel(t)
	dir := t.TempDir()
	t.Chdir(dir)
	path := filepath.Join(dir, config.ProjectDir, "users")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "list.json"), []byte(`{"method":"GET","url":"x.test"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m = step(press(m, "j", "j", "enter"), loadProjectCmd())
	if v := m.View(); !strings.Contains(v, "Project") || !strings.Contains(v, "list") {
		t.Errorf("got\n%s", v)
	}
	if m = press(m, "enter"); m.urlInput.Value() != "x.test" || !m.saved.inProject {
		t.Errorf("url=%q saved=%+v", m.urlInput.Value(), m.saved)
	}
}
