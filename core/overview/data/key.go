package data

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// UserKey is the key kept in this user's settings.
type UserKey struct{}

// Key returns it, making one when there is none.
func (UserKey) Key() (overview.Key, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return Key(filepath.Join(home, ".config", "qbs", "app-key"))
}

// Key returns the key kept in path, making one when there is none. One that others
// could read is replaced.
func Key(path string) (overview.Key, error) {
	for range 2 {
		info, err := os.Stat(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		// Windows keeps no such permissions; a user's folder is their own there.
		if err == nil && (runtime.GOOS == "windows" || info.Mode().Perm()&0o077 == 0) {
			text, err := os.ReadFile(path)
			if key := strings.TrimSpace(string(text)); err != nil || key != "" {
				return overview.Key(key), err
			}
		}
		if err == nil {
			if err := os.Remove(path); err != nil {
				return nil, err
			}
		}
		if err := makeKey(path); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%s does not stay as qbs writes it", path)
}

// makeKey writes a new key whole and then gives it its name, so that two apps that
// start together end up with the same one.
func makeKey(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".app-key-") // only the user can read it
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(rand.Text() + rand.Text() + "\n")
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Link(file.Name(), path); !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}
