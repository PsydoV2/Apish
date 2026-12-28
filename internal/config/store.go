// Package config manages everything apish persists locally: settings, request
// history, environments and saved requests.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DirEnv overrides the directory apish stores its data in.
const DirEnv = "APISH_CONFIG_DIR"

var (
	mu      sync.Mutex
	issued  = map[string]uint64{} // newest ticket handed out per path
	written = map[string]uint64{} // newest ticket written per path
)

// Dir returns the directory holding all apish data files.
//
//   - Linux:   ~/.config/apish
//   - macOS:   ~/Library/Application Support/apish
//   - Windows: %AppData%\apish
func Dir() (string, error) {
	if dir := os.Getenv(DirEnv); dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to locate config directory: %w", err)
	}
	return filepath.Join(base, "apish"), nil
}

// load reads name into v. A missing file leaves v untouched. A file that cannot
// be parsed is moved aside, so that the next save does not destroy its content.
func load(name string, v any) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", name, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		backup := fmt.Sprintf("%s.corrupt-%d", path, time.Now().UnixNano())
		if renameErr := os.Rename(path, backup); renameErr != nil {
			return fmt.Errorf("failed to parse %s: %w", name, errors.Join(err, renameErr))
		}
		return fmt.Errorf("failed to parse %s (kept as %s): %w", name, filepath.Base(backup), err)
	}
	return nil
}

// writer serializes v right away and returns a function that writes it to disk.
//
// Splitting the two lets the UI take the snapshot synchronously and do the I/O
// in the background.
func writer(name string, v any) func() error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return func() error { return fmt.Errorf("failed to encode %s: %w", name, err) }
	}
	dir, err := Dir()
	if err != nil {
		return func() error { return err }
	}
	// The data may contain secrets, so only the user has access.
	return inOrder(filepath.Join(dir, name), func(path string) error {
		return writeFile(path, data, 0o700, 0o600)
	})
}

// inOrder returns a function that runs op on path. If a newer operation on the
// same path was already run it does nothing, so the last change always wins.
func inOrder(path string, op func(path string) error) func() error {
	mu.Lock()
	issued[path]++
	ticket := issued[path]
	mu.Unlock()

	return func() error {
		mu.Lock()
		defer mu.Unlock()
		if written[path] > ticket {
			return nil
		}
		if err := op(path); err != nil {
			return fmt.Errorf("failed to save %s: %w", filepath.Base(path), err)
		}
		written[path] = ticket
		return nil
	}
}

// writeFile replaces path atomically and creates missing directories.
func writeFile(path string, data []byte, dirMode, mode fs.FileMode) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".apish-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Sync(); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
