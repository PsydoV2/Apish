package tui

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PsydoV2/Apish/internal/config"
	"github.com/PsydoV2/Apish/internal/httpclient"
	"github.com/PsydoV2/Apish/internal/webhook"
)

func newTestModel(t *testing.T) Model {
	t.Helper()
	t.Setenv(config.DirEnv, t.TempDir())
	state, err := config.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	return step(New(state, nil, "test"), tea.WindowSizeMsg{Width: 120, Height: 50})
}

func step(m Model, msg tea.Msg) Model {
	next, _ := m.Update(msg)
	return next.(Model)
}

var keyTypes = map[string]tea.KeyType{
	"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "shift+tab": tea.KeyShiftTab,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"ctrl+s": tea.KeyCtrlS, "ctrl+o": tea.KeyCtrlO, "ctrl+n": tea.KeyCtrlN, "ctrl+e": tea.KeyCtrlE, "ctrl+f": tea.KeyCtrlF, "ctrl+g": tea.KeyCtrlG, "ctrl+r": tea.KeyCtrlR,
	"f1": tea.KeyF1, "f2": tea.KeyF2, "f5": tea.KeyF5,
}

func keyMsg(k string) tea.KeyMsg {
	if typ, ok := keyTypes[k]; ok {
		return tea.KeyMsg{Type: typ}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

// press sends named keys; everything else is typed character by character.
func press(m Model, keys ...string) Model {
	for _, k := range keys {
		if _, ok := keyTypes[k]; ok {
			m = step(m, keyMsg(k))
			continue
		}
		for _, r := range k {
			m = step(m, keyMsg(string(r)))
		}
	}
	return m
}

func TestDigitsInAuthFields(t *testing.T) {
	m := press(newTestModel(t), "enter", "tab", "tab", "tab", "3", "user1", "tab", "p4ss123")
	if got := m.auth.spec(); got != (authSpec{kind: authBasic, name: "user1", secret: "p4ss123"}) {
		t.Errorf("got %+v", got)
	}
	m = press(m, "esc", "2", "tok42")
	if got := m.auth.spec(); got != (authSpec{kind: authBearer, secret: "tok42"}) {
		t.Errorf("got %+v", got)
	}
}

func TestSendTakesOverPendingEdit(t *testing.T) {
	m := press(newTestModel(t), "enter", "x.test", "tab", "n", "page", "tab", "2", "ctrl+s")
	if !m.loading || m.sent.URL != "https://x.test?page=2" {
		t.Errorf("loading=%v url=%q notice=%q", m.loading, m.sent.URL, m.notice.text)
	}
}

func TestRawBodySurvivesLeaving(t *testing.T) {
	for _, body := range []string{`[1,2]`, `{"a":{"b":1}}`, `not json`} {
		m := press(newTestModel(t), "enter", "x.test", "f2", "enter", "r", body, "esc", "ctrl+s")
		if m.sent.Body != body {
			t.Errorf("sent %q, want %q", m.sent.Body, body)
		}
	}
	m := press(newTestModel(t), "enter", "x.test", "f2", "enter", "r", "[1]", "ctrl+r")
	if m.bodyMode != bodyModeRaw || !m.notice.isErr {
		t.Error("an array must stay in the raw editor")
	}
	m = press(newTestModel(t), "enter", "x.test", "f2", "enter", "r", `{"a":[1]}`, "ctrl+r")
	if m.bodyMode != bodyModeKV || len(m.bodyKV.pairs) != 1 || m.bodyKV.pairs[0].Value != "[1]" {
		t.Errorf("pairs = %+v", m.bodyKV.pairs)
	}
}

func TestKVEditorCancel(t *testing.T) {
	m := press(newTestModel(t), "enter", "tab", "n", "a", "enter", "1", "enter")
	m = press(m, "enter", "x", "tab", "y", "esc") // cancel editing an existing pair
	if len(m.params.pairs) != 1 || m.params.pairs[0] != (kvPair{Key: "a", Value: "1"}) {
		t.Errorf("pairs = %+v", m.params.pairs)
	}
	if m = press(m, "n", "b", "esc"); len(m.params.pairs) != 1 { // cancel a new pair
		t.Errorf("pairs = %+v", m.params.pairs)
	}
}

func TestMethodWithoutBodyLeavesBodySection(t *testing.T) {
	if m := press(newTestModel(t), "enter", "f2", "enter", "f1"); m.activeField != fieldURL {
		t.Errorf("active field = %v", m.activeField)
	}
}

func TestHistoryRestoresTemplate(t *testing.T) {
	m := newTestModel(t)
	m.envs = config.Environments{Envs: []config.Environment{{Vars: []config.EnvVar{{Key: "host", Value: "x.test"}, {Key: "s", Value: "secret"}}}}}
	m = press(m, "enter", "{{host}}/a", "f2", "tab", "n", "p", "tab", "1", "enter", "tab", "n", "X-A", "tab", "{{s}}", "enter")
	m = press(m, "tab", "tab", "n", "k", "tab", "{{s}}", "ctrl+s")
	if m.sent.URL != "https://x.test/a?p=1" || !strings.Contains(m.sent.Body, "secret") || m.sent.Headers.Get("X-A") != "secret" {
		t.Fatalf("sent %+v", m.sent)
	}
	entry := m.history.Entries[0]
	if strings.Contains(fmt.Sprint(entry), "secret") {
		t.Errorf("history contains the resolved secret: %+v", entry)
	}

	m = step(m, responseMsg{id: m.reqID})
	m = press(m, "e")
	if m.urlInput.Value() != "{{host}}/a" {
		t.Errorf("edit: URL = %q", m.urlInput.Value())
	}
	m = press(m, "ctrl+n", "up")
	if got := m.spec().entry(); !got.SameRequest(entry) {
		t.Errorf("restored %+v, want %+v", got, entry)
	}
	if m = press(m, "down"); m.urlInput.Value() != "" || len(m.params.pairs)+len(m.headers.pairs)+len(m.bodyKV.pairs) != 0 {
		t.Error("form is not empty behind the newest entry")
	}
}

func TestCancelAndStaleResponse(t *testing.T) {
	m := press(newTestModel(t), "enter", "x.test", "ctrl+s")
	first := m.reqID
	if m = press(m, "ctrl+s"); m.reqID != first {
		t.Error("sent twice while loading")
	}
	m = press(m, "esc")
	if m.loading || m.activeView != requestView {
		t.Fatal("request was not canceled")
	}
	if m = step(m, responseMsg{id: first}); m.activeView != requestView {
		t.Error("canceled response changed the view")
	}
	m = press(m, "ctrl+s")
	if m = step(m, responseMsg{id: first}); !m.loading {
		t.Error("stale response was accepted")
	}
}

func TestSendCmd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	m := newTestModel(t)
	msg := sendCmd(t.Context(), 7, httpclient.Request{Method: "GET", URL: srv.URL}, m.settings.Timeout())().(responseMsg)
	if msg.err != nil || msg.id != 7 || msg.resp.Body != `{"ok":true}` || len(msg.body.plain) != 3 {
		t.Errorf("got %+v", msg)
	}
}

func TestSearch(t *testing.T) {
	m := press(newTestModel(t), "enter", "x.test", "ctrl+s")
	var lines []string
	for i := range 200 {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	m = step(m, responseMsg{id: m.reqID, body: renderBody(strings.Join(lines, "\n"), "text/plain")})
	m = press(m, "/", "LINE 15", "enter")
	if len(m.response.matches) != 11 || m.response.matches[0] != 15 {
		t.Fatalf("matches = %v", m.response.matches)
	}
	if m = press(m, "n"); m.response.match != 1 || !strings.Contains(m.View(), "line 150") {
		t.Error("n did not jump to the second match")
	}
	if m = press(m, "/", "zzz", "enter"); !m.notice.isErr {
		t.Error("missing notice")
	}
}

func TestCurlImport(t *testing.T) {
	m := newTestModel(t)
	m.auth = m.auth.withSpec(authSpec{kind: authBearer, secret: "other"})
	long := strings.Repeat("c", 3000)
	m = press(m, "enter")
	m = step(m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("curl 'x.test' \\\n  -H 'Cookie: " + long + "' \\\n  -d '[1,\n2]'")})
	if len(m.headers.pairs) != 2 || m.headers.pairs[0].Value != long || m.rawBody() != "[1,\n2]" || m.auth.kind != authNone {
		t.Errorf("headers=%d body=%q auth=%v notice=%q", len(m.headers.pairs), m.rawBody(), m.auth.kind, m.notice.text)
	}
	// Without bracketed paste, a multi-line command arrives as keys.
	m = press(newTestModel(t), "enter", `curl -X POST \`, "enter", `  x.test \`, "enter", "-H 'A: 1'", "enter")
	if m.method() != "POST" || m.urlInput.Value() != "x.test" || len(m.headers.pairs) != 1 {
		t.Errorf("method=%s url=%q headers=%v", m.method(), m.urlInput.Value(), m.headers.pairs)
	}
}

func TestDeleteNeedsConfirmation(t *testing.T) {
	m := newTestModel(t)
	m.envs = config.Environments{Active: 1, Envs: []config.Environment{{Name: "a"}, {Name: "staging"}, {Name: "prod"}}}
	m = press(m, "j", "j", "j", "j", "enter", "k", "d", "j", "k", "d")
	if len(m.envs.Envs) != 3 {
		t.Fatal("deleted without confirmation")
	}
	if m = press(m, "d"); len(m.envs.Envs) != 2 || m.envs.ActiveName() != "staging" {
		t.Errorf("envs = %+v", m.envs)
	}
	if m = press(m, "enter"); m.envs.Active != -1 {
		t.Error("active environment was not deactivated")
	}
}

func TestEnvEdit(t *testing.T) {
	m := press(newTestModel(t), "j", "j", "j", "j", "enter", "n", "tab", "n", "host", "tab", "x.test", "ctrl+s")
	if len(m.envs.Envs) != 1 || m.envs.Envs[0].Name != "new-env" || m.envs.Envs[0].Vars[0] != (config.EnvVar{Key: "host", Value: "x.test"}) {
		t.Errorf("envs = %+v", m.envs)
	}
}

func TestCollections(t *testing.T) {
	m := press(newTestModel(t), "enter", "x.test", "tab", "tab", "tab", "2", "literal", "ctrl+o", "users/list", "enter")
	saved := m.collections.Requests[0]
	if saved.Path() != "users/list" || saved.Auth.Kind != "bearer" || saved.Auth.Secret != "" || !strings.Contains(m.notice.text, "without the secret") {
		t.Fatalf("saved %+v, notice %q", saved, m.notice.text)
	}
	m = m.applyEntry(config.HistoryEntry{URL: "y.test"})
	m.saved = savedRef{}
	m = press(m, "ctrl+o", "users/list", "enter")
	if m.collections.Requests[0].Request.URL != "x.test" || !m.notice.isErr {
		t.Fatal("overwritten without confirmation")
	}
	if m = press(m, "enter"); m.collections.Requests[0].Request.URL != "y.test" {
		t.Error("not overwritten after confirmation")
	}
	m.activeView = collectionsView
	if m = press(m, "enter"); m.activeView != requestView || m.saved.path != "users/list" || m.auth.token.Value() != "" {
		t.Errorf("view=%v path=%q token=%q", m.activeView, m.saved.path, m.auth.token.Value())
	}
	if m = press(m, "esc"); m.activeView != collectionsView {
		t.Error("Esc does not lead back to the collections")
	}
}

func startWebhook(t *testing.T) Model {
	t.Helper()
	srv, err := webhook.Listen("127.0.0.1", 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	m := press(newTestModel(t), "j", "j", "j", "enter", "enter")
	if !m.hook.starting {
		t.Fatal("not starting")
	}
	return step(m, webhookStartedMsg{srv: srv})
}

func TestWebhookErrorIsShown(t *testing.T) {
	m := press(newTestModel(t), "j", "j", "j", "enter", "enter")
	m = step(m, webhookStartedMsg{err: errors.New("port in use")})
	if m.activeView != webhookSetupView || !strings.Contains(m.View(), "port in use") {
		t.Errorf("view=%v", m.activeView)
	}
}

func TestWebhookSelectionAndReplay(t *testing.T) {
	m := startWebhook(t)
	capture := func(path string) {
		m = step(m, webhookRequestMsg{srv: m.hook.srv, req: webhook.Request{
			Method: "POST", Path: path, Body: "{\"b\":\t1}\r\n",
			Headers: http.Header{"X-Signature": {"abc"}, "Host": {"h"}, "Content-Length": {"9"}},
		}})
	}
	capture("/first?x=1")
	m = press(m, "enter")
	capture("/second")
	if m.hook.current.Path != "/first?x=1" || m.hook.cursor != 1 {
		t.Errorf("detail=%q cursor=%d", m.hook.current.Path, m.hook.cursor)
	}

	m.auth = m.auth.withSpec(authSpec{kind: authBearer, secret: "other"})
	m = press(m, "r", "ctrl+s")
	if m.sent.URL != "http://localhost:3000/first?x=1" || m.sent.Body != "{\"b\":\t1}\r\n" {
		t.Errorf("sent %q %q", m.sent.URL, m.sent.Body)
	}
	if h := m.sent.Headers; h.Get("X-Signature") != "abc" || h.Get("Host") != "" || h.Get("Content-Length") != "" || h.Get("Authorization") != "" {
		t.Errorf("headers = %v", h)
	}
	m = press(m, "esc", "esc")
	if m.activeView != webhookLiveView || m.hook.srv == nil {
		t.Error("Esc does not lead back to the running server")
	}
	m = press(m, "esc", "esc")
	if m.activeView != menuView || !strings.Contains(m.View(), "running") {
		t.Error("menu does not show the running server")
	}
	if m = press(m, "enter", "s"); m.hook.srv != nil {
		t.Error("server was not stopped")
	}
}

func TestSettings(t *testing.T) {
	m := newTestModel(t)
	m.activeView = settingsView
	m = press(m, "right", "j", "left", "j", "j", "right")
	want := config.Settings{TimeoutSeconds: 30, HistorySize: 50, Theme: config.ThemeAuto, WebhookPublic: true}
	if m.settings != want {
		t.Errorf("got %+v, want %+v", m.settings, want)
	}
	for _, tt := range [][3]int{{12, 1, 15}, {12, -1, 10}, {999, 1, 300}, {999, -1, 300}, {5, -1, 5}, {1, -1, 5}} {
		if got := stepValue([]int{5, 10, 15, 300}, tt[0], tt[1]); got != tt[2] {
			t.Errorf("stepValue(%d, %d) = %d, want %d", tt[0], tt[1], got, tt[2])
		}
	}
}

// Every screen has to fill the window exactly. If one is higher, the terminal cuts off its top.
func TestScreensFit(t *testing.T) {
	var many []kvPair
	for i := range 30 {
		many = append(many, kvPair{Key: fmt.Sprintf("Some-Long-Header-Name-%d", i), Value: strings.Repeat("v", 80)})
	}
	base := newTestModel(t)
	base.envs.Envs = []config.Environment{{Name: "staging"}}
	base.envs.Active = 0
	for i := range 40 {
		base.envs.Envs = append(base.envs.Envs, config.Environment{Name: fmt.Sprint("env", i)})
		base.collections = base.collections.Put(config.SavedRequest{Collection: fmt.Sprint("c", i), Name: "n", Request: config.HistoryEntry{Method: "GET", URL: strings.Repeat("u", 200)}})
	}

	base.project = config.Project{Dir: strings.Repeat("d", 300), Found: true, Collections: base.collections}

	screens := map[string]Model{"menu": base}
	for f := fieldURL; f <= fieldCaptures; f++ {
		m := press(base, "enter", "f2")
		m.urlInput.SetValue(strings.Repeat("ä", 300))
		m.params, m.headers = m.params.withPairs(many), m.headers.withPairs(many)
		m.bodyKV = m.bodyKV.withPairs(many)
		m.captures = m.captures.withPairs(many)
		m.auth = m.auth.withSpec(authSpec{kind: authBasic})
		m, _ = m.focusField(f)
		screens[fmt.Sprint("request", f)] = m
		if f == fieldBody {
			screens["raw"] = press(m, "r")
			screens["save"] = press(m, "ctrl+o")
		}
	}
	for name, v := range map[string]view{"collections": collectionsView, "envs": envListView, "settings": settingsView, "webhook setup": webhookSetupView} {
		m := base
		m.activeView = v
		screens[name] = m
	}
	envEdit, _ := base.editEnv(0, base.envs.Envs[0])
	envEdit.envVars = envEdit.envVars.withPairs(many)
	screens["env edit"] = press(envEdit, "tab")
	for i := range 60 {
		base.history = base.history.Add(config.HistoryEntry{Method: "OPTIONS", URL: fmt.Sprint(i, strings.Repeat("u", 200)), Status: 200, Sent: time.Now().Add(-48 * time.Hour)}, 100)
	}
	screens["history"] = press(base, "j", "enter")

	resp := press(base, "enter", "x.test/"+strings.Repeat("p", 200), "ctrl+s")
	body := renderBody(strings.Repeat(strings.Repeat("w", 300)+"\n", 100), "text/plain")
	screens["response"] = step(resp, responseMsg{id: resp.reqID, resp: httpclient.Response{StatusCode: 200, Status: "200 OK", Headers: http.Header{"X-A": {"1"}}}, body: body})
	screens["pick"] = press(screens["response"], "v")
	pick := step(resp, responseMsg{id: resp.reqID, resp: httpclient.Response{StatusCode: 200, Body: `{"` + strings.Repeat("k", 200) + `":"` + strings.Repeat("v\n", 200) + `"}`}})
	screens["pick list"] = press(pick, "v")
	screens["pick name"] = press(pick, "v", "enter")
	screens["error"] = step(resp, responseMsg{id: resp.reqID, err: errors.New(strings.Repeat("some error ", 20))})

	hook := startWebhook(t)
	for range 50 {
		hook = step(hook, webhookRequestMsg{srv: hook.hook.srv, req: webhook.Request{Method: "POST", Path: "/" + strings.Repeat("p", 200), Body: strings.Repeat("x\n", 100)}})
	}
	screens["webhook list"] = hook
	screens["webhook detail"] = press(hook, "enter")

	for name, m := range screens {
		for _, size := range [][2]int{{80, 24}, {80, 41}, {100, 29}, {100, 30}, {100, 45}, {120, 50}, {139, 40}, {140, 24}, {200, 60}} {
			out := step(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]}).View()
			if w, h := lipgloss.Width(out), lipgloss.Height(out); w != size[0] || h != size[1] {
				t.Errorf("%s at %dx%d: rendered %dx%d", name, size[0], size[1], w, h)
			}
		}
	}
}

func TestUnknownVariableInURL(t *testing.T) {
	m := press(newTestModel(t), "enter", "{{host}}/x", "ctrl+s")
	if m.loading || !strings.Contains(m.notice.text, "{{host}} is not set") {
		t.Errorf("loading=%v notice=%q", m.loading, m.notice.text)
	}
}

func TestCollapsedSectionsAreSingleLines(t *testing.T) {
	m := press(newTestModel(t), "enter", "f2", "tab")
	m.historyIdx = 0
	for _, want := range []string{"URL         (empty)", "Body        (none)"} {
		if !strings.Contains(m.View(), want) {
			t.Errorf("%q not found in\n%s", want, m.View())
		}
	}
}

func TestDraftIsKept(t *testing.T) {
	m := press(newTestModel(t), "enter", "x.test/draft", "tab", "n", "p", "tab", "1", "enter", "esc", "esc")
	if m.activeView != menuView || !strings.Contains(m.View(), "Continue with GET x.test/draft") {
		t.Fatalf("menu:\n%s", m.View())
	}
	if m = press(m, "enter"); m.urlInput.Value() != "x.test/draft" || len(m.params.pairs) != 1 {
		t.Error("draft was lost")
	}
	if m = press(m, "ctrl+n"); m.urlInput.Value() == "" {
		t.Error("discarded without confirmation")
	}
	if m = press(m, "ctrl+n"); m.urlInput.Value() != "" {
		t.Error("not discarded after confirmation")
	}
	m = press(m, "sent.test", "ctrl+s", "esc", "ctrl+n", "draft", "up")
	if m.urlInput.Value() != "sent.test" {
		t.Errorf("history: %q", m.urlInput.Value())
	}
	if m = press(m, "down"); m.urlInput.Value() != "draft" {
		t.Errorf("draft after history: %q", m.urlInput.Value())
	}
}

func TestSwitchEnvironmentInRequest(t *testing.T) {
	m := newTestModel(t)
	m.envs = config.Environments{Active: 0, Envs: []config.Environment{{Name: "staging"}, {Name: "prod"}}}
	m = press(m, "enter", "x.test", "tab", "ctrl+e", "j", "enter")
	if m.activeView != requestView || m.envs.ActiveName() != "prod" || m.urlInput.Value() != "x.test" || m.activeField != fieldParams {
		t.Errorf("view=%v env=%q url=%q field=%v", m.activeView, m.envs.ActiveName(), m.urlInput.Value(), m.activeField)
	}
	if m = press(m, "ctrl+e", "esc"); m.activeView != requestView {
		t.Error("Esc does not lead back to the request")
	}
}

func TestMissingVariables(t *testing.T) {
	m := press(newTestModel(t), "enter", "x.test", "tab", "tab", "tab", "2", "{{token}}")
	if !strings.Contains(m.View(), "Not set: {{token}}") {
		t.Error("no warning in the form")
	}
	if m = press(m, "ctrl+s"); m.loading || !strings.Contains(m.notice.text, "{{token}} is not set") {
		t.Errorf("sent without confirmation, notice %q", m.notice.text)
	}
	if m = press(m, "ctrl+s"); !m.loading || m.sent.Headers.Get("Authorization") != "Bearer {{token}}" {
		t.Error("not sent after confirmation")
	}
}

func TestResendAndReturn(t *testing.T) {
	m := press(newTestModel(t), "enter", "x.test", "ctrl+g")
	if m.activeView != requestView || m.notice.text == "" {
		t.Error("ctrl+g without a response")
	}
	m = press(m, "ctrl+s")
	m = step(m, responseMsg{id: m.reqID, resp: httpclient.Response{StatusCode: 201, Duration: time.Second}})
	if e := m.history.Entries[0]; e.Status != 201 || e.Duration != time.Second || e.Sent.IsZero() {
		t.Errorf("history entry = %+v", e)
	}
	first := m.reqID
	if m = press(m, "r"); !m.loading || m.reqID == first || len(m.history.Entries) != 1 {
		t.Error("r did not send again")
	}
	m = press(m, "esc", "ctrl+g") // cancel, then look at the old response
	if m.activeView != responseView || m.response.resp.StatusCode != 201 {
		t.Error("old response is gone")
	}
	if m = press(m, "esc"); m.activeView != requestView || m.urlInput.Value() != "x.test" {
		t.Error("Esc does not lead back to the request")
	}
}

func TestHistoryList(t *testing.T) {
	m := newTestModel(t)
	for i, method := range []string{"GET", "POST", "GET"} {
		m.history = m.history.Add(config.HistoryEntry{Method: method, URL: fmt.Sprint("x.test/", i), Status: 200 + i}, 10)
	}
	m = press(m, "enter", "ctrl+f", "get X.TEST")
	if got := fmt.Sprint(m.historyMatches()); got != "[2 0]" {
		t.Errorf("matches = %s", got)
	}
	if m = press(m, "down", "enter"); m.activeView != requestView || m.urlInput.Value() != "x.test/0" {
		t.Errorf("view=%v url=%q", m.activeView, m.urlInput.Value())
	}
	if m = press(m, "ctrl+f", "nothing", "enter", "esc"); m.activeView != requestView {
		t.Error("Esc does not lead back to the request")
	}
}

func TestSplitView(t *testing.T) {
	m := step(press(newTestModel(t), "enter", "x.test"), tea.WindowSizeMsg{Width: 160, Height: 40})
	if v := m.View(); !strings.Contains(v, "Request") || !strings.Contains(v, "Nothing sent yet") {
		t.Errorf("got\n%s", v)
	}
	m = press(m, "ctrl+s")
	m = step(m, responseMsg{id: m.reqID, resp: httpclient.Response{StatusCode: 200, Status: "200 OK"}, body: renderBody("hello", "text/plain")})
	if v := m.View(); !strings.Contains(v, "x.test") || !strings.Contains(v, "hello") || !strings.Contains(v, "200 OK") {
		t.Errorf("got\n%s", v)
	}
}
