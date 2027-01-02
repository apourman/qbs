package data_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/apourman/qbs/core/backlog/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, to, path string) {
	t.Helper()
	if err := os.Symlink(to, path); err != nil {
		t.Skip("no symbolic links here: ", err)
	}
}

func TestFilesOfALinkedFolderKeepWorking(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "vault", "items", "assets", "1.png"), "png")
	write(t, filepath.Join(home, "vault", "pictures", "2.png"), "png")
	link(t, filepath.Join("..", "..", "pictures", "2.png"), filepath.Join(home, "vault", "items", "assets", "2.png"))
	link(t, filepath.Join(home, "vault"), filepath.Join(home, ".backlog"))
	files := data.Files{Dir: filepath.Join(home, ".backlog")}
	for _, name := range []string{"items/assets/1.png", "items/assets/2.png"} {
		if got, err := fs.ReadFile(files, name); err != nil || string(got) != "png" {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}
	if list, err := fs.ReadDir(files, "items/assets"); err != nil || len(list) != 2 {
		t.Errorf("the folder lists %v, %v, want both pictures", list, err)
	}
}

func TestFilesHoldNothingFromOutsideTheirFolder(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "outside", "private.md"), "private")
	dir := filepath.Join(home, "project")
	write(t, filepath.Join(dir, "own.md"), "own")
	link(t, "../outside", filepath.Join(dir, "folder"))
	link(t, "../outside/private.md", filepath.Join(dir, "file.md"))
	link(t, filepath.Join(home, "outside", "private.md"), filepath.Join(dir, "whole-path.md"))
	for _, name := range []string{"folder", "folder/private.md", "file.md", "whole-path.md", "../outside/private.md", "missing.md"} {
		if got, err := fs.ReadFile(data.Files{Dir: dir}, name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s = %q, %v, want none", name, got, err)
		}
	}
	if _, err := (data.Files{}).Open("own.md"); err == nil {
		t.Error("a project without the folder has files")
	}
}

func TestFilesDoNotWaitForAPipe(t *testing.T) {
	dir := t.TempDir()
	if err := exec.Command("mkfifo", filepath.Join(dir, "spec.md")).Run(); err != nil {
		t.Skip("no pipes here: ", err)
	}
	answer := make(chan error, 1)
	go func() {
		_, err := data.Files{Dir: dir}.Open("spec.md")
		answer <- err
	}()
	select {
	case err := <-answer:
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a pipe opens: %v", err)
		}
	case <-time.After(machine.Patience):
		t.Error("it waits for someone to write into the pipe")
	}
}
