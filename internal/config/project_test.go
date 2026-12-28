package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindProject(t *testing.T) {
	root := t.TempDir()
	repo, sub := filepath.Join(root, "repo"), filepath.Join(root, "repo", "a", "b")
	for _, dir := range []string{sub, filepath.Join(repo, ".git"), filepath.Join(root, ProjectDir)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The one outside of the repository must not be used.
	if got, found := findProject(sub); got != filepath.Join(repo, ProjectDir) || found {
		t.Errorf("got %s, %v", got, found)
	}
	if err := os.Mkdir(filepath.Join(repo, "a", ProjectDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, found := findProject(sub); got != filepath.Join(repo, "a", ProjectDir) || !found {
		t.Errorf("got %s, %v", got, found)
	}
}

func TestProjectRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())
	p, err := LoadProject()
	if err != nil || p.Found {
		t.Fatalf("got %+v, %v", p, err)
	}
	reqs := []SavedRequest{
		{Collection: "users", Name: "create", Auth: &Auth{Kind: "bearer", Secret: "{{token}}"}, Request: HistoryEntry{
			Method: "POST", URL: "{{host}}/u?a=1&b=2", Params: []KV{{"p", "1"}}, Headers: []KV{{"X", "y"}},
			Body: "{\n  \"a\": 1\n}", Captures: []KV{{"id", "data.id"}}}},
		{Collection: "users", Name: "nested/text", Request: HistoryEntry{Method: "PUT", URL: "u", Body: "a=1&b\n"}},
	}
	for _, r := range reqs {
		var write func() error
		if p, write, err = p.Put(r); err != nil {
			t.Fatal(err)
		}
		if err := write(); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(ProjectDir, "users", "create.json"))
	if err != nil || !strings.Contains(string(data), "a=1&b=2") || !strings.Contains(string(data), "\"body\": {\n    \"a\": 1") {
		t.Errorf("file = %s, %v", data, err)
	}

	got, err := LoadProject()
	if err != nil || !got.Found || len(got.Requests) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	for i, r := range reqs {
		if g := got.Requests[i]; g.Path() != r.Path() || !g.Request.SameRequest(r.Request) || (g.Auth == nil) != (r.Auth == nil) {
			t.Errorf("got %+v, want %+v", g, r)
		}
	}

	got, remove, err := got.Delete(got.Index("USERS/create"))
	if err != nil || len(got.Requests) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ProjectDir, "users", "create.json")); !os.IsNotExist(err) {
		t.Error("file still exists")
	}
}

func TestBrokenProjectFileIsSkippedAndKept(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join(ProjectDir, "c")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken.json")
	for path, content := range map[string]string{
		broken: "<<<<<<< HEAD", filepath.Join(dir, "ok.json"): `{"method":"GET","url":"x"}`,
		filepath.Join(ProjectDir, "other.json"): "{}", filepath.Join(dir, "notes.txt"): "",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := LoadProject()
	if err == nil || !strings.Contains(err.Error(), "broken.json") || len(p.Requests) != 1 {
		t.Errorf("got %+v, %v", p.Requests, err)
	}
	_, write, err := p.Put(SavedRequest{Collection: "c", Name: "broken", Request: HistoryEntry{Method: "GET", URL: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := write(); err == nil {
		t.Error("broken file was overwritten")
	}
	if data, _ := os.ReadFile(broken); string(data) != "<<<<<<< HEAD" {
		t.Error("broken file was changed")
	}
}

func TestProjectFileNames(t *testing.T) {
	p := Project{Dir: "x"}
	for _, path := range []string{"../a", "a/..", "a/b:c", "a/nul", "a/com1.x", "a/.hidden", "a/b.", "a/ b", "a//b", `a/b\c`, "a/b\n"} {
		col, name, _ := strings.Cut(path, "/")
		if _, _, err := p.Put(SavedRequest{Collection: col, Name: name}); err == nil {
			t.Errorf("%q was accepted", path)
		}
	}
	if _, _, err := p.Put(SavedRequest{Collection: "Nutzer", Name: "löschen & v1.2"}); err != nil {
		t.Error(err)
	}
}

func TestWithVar(t *testing.T) {
	e := Environments{Envs: []Environment{{Vars: []EnvVar{{"a", "1"}}}}}
	got := e.WithVar("a", "2").WithVar("b", "3")
	if m := got.VarMap(); m["a"] != "2" || m["b"] != "3" || e.VarMap()["a"] != "1" {
		t.Errorf("got %v, original %v", m, e.VarMap())
	}
}
