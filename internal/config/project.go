package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// ProjectDir is the directory in a project that holds its saved requests, one
// file per request: .apish/<collection>/<name>.json
const ProjectDir = ".apish"

// Project holds the saved requests that belong to the current directory.
type Project struct {
	Dir   string // path of the .apish directory
	Found bool   // the directory exists
	Collections
}

// projectFile is the content of a request file. It is meant to be read in diffs.
type projectFile struct {
	Method   string          `json:"method"`
	URL      string          `json:"url"`
	Params   []KV            `json:"params,omitempty"`
	Headers  []KV            `json:"headers,omitempty"`
	Auth     *Auth           `json:"auth,omitempty"`
	Body     json.RawMessage `json:"body,omitempty"` // JSON object or array, or any other text as a string
	Captures []KV            `json:"captures,omitempty"`
}

// findProject looks for the project directory in dir and its parents, up to the
// root of the Git repository. If there is none, it returns where to create it.
func findProject(dir string) (path string, found bool) {
	for cur := dir; ; {
		path = filepath.Join(cur, ProjectDir)
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path, true
		}
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return path, false
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Join(dir, ProjectDir), false
		}
		cur = parent
	}
}

// LoadProject reads the requests of the project in the working directory. Files
// that cannot be read are reported and skipped, but never changed.
func LoadProject() (Project, error) {
	wd, err := os.Getwd()
	if err != nil {
		return Project{}, fmt.Errorf("failed to find the working directory: %w", err)
	}
	var p Project
	p.Dir, p.Found = findProject(wd)
	if !p.Found {
		return p, nil
	}

	var errs []error
	err = filepath.WalkDir(p.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		rel, err := filepath.Rel(p.Dir, path)
		if err != nil {
			return err
		}
		name, isJSON := strings.CutSuffix(filepath.ToSlash(rel), ".json")
		// Files directly in .apish are not requests.
		if d.IsDir() || !isJSON || !strings.Contains(name, "/") {
			return nil
		}
		req, err := readRequest(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to read %s: %w", filepath.Join(ProjectDir, rel), err))
			return nil
		}
		req.Collection, req.Name = SplitPath(name)
		p.Requests = append(p.Requests, req)
		return nil
	})
	sortRequests(p.Requests)
	return p, errors.Join(append(errs, err)...)
}

func readRequest(path string) (SavedRequest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return SavedRequest{}, err
	}
	var f projectFile
	if err := json.Unmarshal(data, &f); err != nil {
		return SavedRequest{}, err
	}
	if f.URL == "" || f.Method == "" {
		return SavedRequest{}, errors.New("method or url is missing")
	}
	entry := HistoryEntry{URL: f.URL, Method: f.Method, Params: f.Params, Headers: f.Headers, Captures: f.Captures}
	switch {
	case len(f.Body) == 0 || string(f.Body) == "null":
	case f.Body[0] == '"':
		if err := json.Unmarshal(f.Body, &entry.Body); err != nil {
			return SavedRequest{}, err
		}
	default:
		var buf bytes.Buffer
		if err := json.Indent(&buf, f.Body, "", "  "); err != nil {
			return SavedRequest{}, err
		}
		entry.Body = buf.String()
	}
	return SavedRequest{Request: entry, Auth: f.Auth}, nil
}

// Index is like Collections.Index, but ignores case as some file systems do.
func (p Project) Index(path string) int {
	return slices.IndexFunc(p.Requests, func(r SavedRequest) bool { return strings.EqualFold(r.Path(), path) })
}

// Put returns the project with req added or replaced, and a function that
// writes its file.
func (p Project) Put(req SavedRequest) (Project, func() error, error) {
	path, err := p.file(req)
	if err != nil {
		return p, nil, err
	}
	r := req.Request
	f := projectFile{Method: r.Method, URL: r.URL, Params: r.Params, Headers: r.Headers, Auth: req.Auth, Captures: r.Captures}
	if body := strings.TrimSpace(r.Body); body != "" && (body[0] == '{' || body[0] == '[') && json.Valid([]byte(body)) {
		f.Body = json.RawMessage(body)
	} else if r.Body != "" {
		if f.Body, err = json.Marshal(r.Body); err != nil {
			return p, nil, fmt.Errorf("failed to encode body: %w", err)
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keeps the & in URLs readable
	enc.SetIndent("", "  ")
	if err := enc.Encode(f); err != nil {
		return p, nil, fmt.Errorf("failed to encode request: %w", err)
	}

	i := p.Index(req.Path())
	if i >= 0 {
		p.Collections = p.Collections.Delete(i)
	}
	p.Collections = p.Collections.Put(req)
	p.Found = true
	return p, inOrder(path, func(path string) error {
		if i < 0 {
			// The file may be one that could not be read, or was added just now.
			if _, err := os.Lstat(path); err == nil {
				return errors.New("the file already exists, but was not loaded")
			}
		}
		return writeFile(path, buf.Bytes(), 0o755, 0o644)
	}), nil
}

// Delete returns the project without request i, and a function that removes
// its file.
func (p Project) Delete(i int) (Project, func() error, error) {
	path, err := p.file(p.Requests[i])
	if err != nil {
		return p, nil, err
	}
	p.Collections = p.Collections.Delete(i)
	return p, inOrder(path, func(path string) error {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}), nil
}

// file returns the path of a request file. The name has to be usable on all
// systems, because the files are shared.
func (p Project) file(req SavedRequest) (string, error) {
	for _, part := range strings.Split(req.Path(), "/") {
		base, _, _ := strings.Cut(strings.ToUpper(part), ".")
		reserved := []string{"CON", "PRN", "AUX", "NUL"}
		isPort := len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && unicode.IsDigit(rune(base[3]))
		if part == "" || strings.HasPrefix(part, ".") || strings.TrimRight(part, ". ") != part || strings.TrimSpace(part) != part ||
			strings.ContainsAny(part, `\:*?"<>|`) || strings.ContainsFunc(part, unicode.IsControl) ||
			slices.Contains(reserved, base) || isPort {
			return "", fmt.Errorf("%q cannot be used as a file name", part)
		}
	}
	return filepath.Join(p.Dir, filepath.FromSlash(req.Path())+".json"), nil
}
