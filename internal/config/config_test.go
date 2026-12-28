package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	t.Setenv(DirEnv, filepath.Join(t.TempDir(), "apish"))

	h := History{}.Add(HistoryEntry{URL: "{{host}}/x", Method: "POST", Params: []KV{{"a", "1"}}, Body: "{}"}, 10)
	if err := HistoryWriter(h)(); err != nil {
		t.Fatal(err)
	}
	got, err := LoadHistory()
	if err != nil || !reflect.DeepEqual(got, h) {
		t.Fatalf("got %+v, %v", got, err)
	}

	if runtime.GOOS != "windows" {
		dir, _ := Dir()
		info, err := os.Stat(filepath.Join(dir, historyFile))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v, %v", info.Mode(), err)
		}
	}
}

func TestFirstStart(t *testing.T) {
	t.Setenv(DirEnv, t.TempDir())
	if e, err := LoadEnvs(); err != nil || e.Active != -1 {
		t.Errorf("envs = %+v, %v", e, err)
	}
	if s, err := LoadSettings(); err != nil || s != DefaultSettings() {
		t.Errorf("settings = %+v, %v", s, err)
	}
}

func TestCorruptFileIsKept(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(DirEnv, dir)
	if err := os.WriteFile(filepath.Join(dir, envsFile), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadEnvs(); err == nil {
		t.Fatal("expected an error")
	}
	files, _ := filepath.Glob(filepath.Join(dir, envsFile+".corrupt-*"))
	if len(files) != 1 {
		t.Fatalf("backup files = %v", files)
	}
	if data, _ := os.ReadFile(files[0]); !strings.Contains(string(data), "broken") {
		t.Errorf("backup content = %q", data)
	}
}

func TestOlderSnapshotDoesNotOverwriteNewer(t *testing.T) {
	t.Setenv(DirEnv, t.TempDir())
	older := HistoryWriter(History{Entries: []HistoryEntry{{URL: "old"}}})
	newer := HistoryWriter(History{Entries: []HistoryEntry{{URL: "new"}}})
	if err := newer(); err != nil {
		t.Fatal(err)
	}
	if err := older(); err != nil {
		t.Fatal(err)
	}
	if h, _ := LoadHistory(); h.Entries[0].URL != "new" {
		t.Errorf("got %q", h.Entries[0].URL)
	}
}

func TestHistoryLimitAndDuplicates(t *testing.T) {
	var h History
	for _, u := range []string{"a", "b", "b", "c"} {
		h = h.Add(HistoryEntry{URL: u}, 2)
	}
	if len(h.Entries) != 2 || h.Entries[0].URL != "b" || h.Entries[1].URL != "c" {
		t.Errorf("got %+v", h.Entries)
	}
}

func TestDeleteEnvKeepsActive(t *testing.T) {
	envs := Environments{Envs: []Environment{{Name: "a"}, {Name: "staging"}, {Name: "prod"}}}
	for _, tt := range []struct {
		active, del int
		want        string
	}{
		{1, 0, "staging"}, {1, 2, "staging"}, {1, 1, ""}, {2, 2, ""}, {-1, 0, ""},
	} {
		envs.Active = tt.active
		if got := envs.Delete(tt.del).ActiveName(); got != tt.want {
			t.Errorf("active %d, delete %d: got %q, want %q", tt.active, tt.del, got, tt.want)
		}
	}
	if len(envs.Envs) != 3 || envs.Envs[0].Name != "a" {
		t.Error("Delete modified the original")
	}
}

func TestCollections(t *testing.T) {
	var c Collections
	c = c.Put(SavedRequest{Collection: "users", Name: "list"})
	c = c.Put(SavedRequest{Collection: "auth", Name: "login"})
	c = c.Put(SavedRequest{Collection: "users", Name: "list", Request: HistoryEntry{URL: "u"}})
	if len(c.Requests) != 2 || c.Requests[0].Path() != "auth/login" || c.Requests[1].Request.URL != "u" {
		t.Errorf("got %+v", c.Requests)
	}
	for in, want := range map[string]string{"a": "default/a", "x / y": "x/y", "x/y/z": "x/y/z", "/a": "default/a"} {
		col, name := SplitPath(in)
		if got := col + "/" + name; got != want {
			t.Errorf("SplitPath(%q) = %q, want %q", in, got, want)
		}
	}
}
