package agentfiles

import (
	"fmt"
	"os"
	"path/filepath"

	app "github.com/apourman/qbs/internal/app/agents"
	"github.com/apourman/qbs/internal/domain/agents"
)

// Dirs returns each harness's per-user agent directory.
func Dirs() (map[agents.Harness]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user home: %w", err)
	}
	return map[agents.Harness]string{
		agents.Codex:    filepath.Join(home, ".codex", "agents"),
		agents.Claude:   filepath.Join(home, ".claude", "agents"),
		agents.OpenCode: filepath.Join(home, ".config", "opencode", "agents"),
	}, nil
}

// Store keeps agent files on disk.
type Store struct{}

// Read returns the regular file at path.
func (Store) Read(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, app.ErrNotRegular
	}
	return os.ReadFile(path)
}

// Write replaces path with data through a temporary file beside it, so a
// failed write leaves the old file.
func (Store) Write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".qbs-agent-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
