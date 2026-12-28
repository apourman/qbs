// Package files keeps the workspace use cases' files on disk.
package files

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Harnesses finds the harnesses' instruction files.
type Harnesses struct{}

// InstructionFiles returns the rules file QBS owns for Claude and the global
// AGENTS.md files Codex and OpenCode read, honoring CODEX_HOME.
func (Harnesses) InstructionFiles() (rules string, shared []string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, fmt.Errorf("resolve user home: %w", err)
	}
	codexHome := os.Getenv("CODEX_HOME")
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	return filepath.Join(home, ".claude", "rules", "qbs.md"), []string{
		filepath.Join(codexHome, "AGENTS.md"),
		filepath.Join(home, ".config", "opencode", "AGENTS.md"),
	}, nil
}

// Store reads and writes files on the local disk.
type Store struct{}

func (Store) Stat(path string) (fs.FileInfo, error)  { return os.Stat(path) }
func (Store) Lstat(path string) (fs.FileInfo, error) { return os.Lstat(path) }
func (Store) Resolve(path string) (string, error)    { return filepath.EvalSymlinks(path) }
func (Store) Read(path string) ([]byte, error)       { return os.ReadFile(path) }
func (Store) MkdirAll(path string) error             { return os.MkdirAll(path, 0o755) }
func (Store) Remove(path string) error               { return os.Remove(path) }

// SameFile asks the system what a and b open.
func (Store) SameFile(a, b string) (bool, error) {
	first, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	second, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(first, second), nil
}

// Write replaces the file at path with data, creating its directory.
func (Store) Write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
