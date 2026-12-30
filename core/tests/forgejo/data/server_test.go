package data_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/forgejo/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// none is a computer on which no sandbox runs.
type none struct{ shared.Sandboxes }

func (none) List(context.Context) ([]shared.MadeSandbox, error) { return nil, nil }

// While Forgejo is off, any program can answer on its port. It must not be taken for Forgejo,
// which would be sent the key and the password.
func TestAnotherProgramOnThePortIsNotForgejo(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/healthz" {
			t.Error("it was asked", r.URL.Path)
		}
	}))
	defer other.Close()
	port := other.Listener.Addr().(*net.TCPAddr).Port
	dir := t.TempDir()
	saved := filepath.Join(dir, "data")
	if err := os.Mkdir(saved, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"account.json": fmt.Sprintf(`{"port":%d,"user":"me","password":"secret"}`, port), "disk.raw": ""} {
		if err := os.WriteFile(filepath.Join(saved, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server := &data.Server{Sandboxes: none{}, Dir: dir}
	if server.Answers(t.Context()) || !server.Absent(t.Context(), other.URL) {
		t.Error("it is taken for Forgejo")
	}
	if _, err := server.Knows(t.Context()); err == nil {
		t.Error("it was told the password")
	}
	if err := server.Start(t.Context()); err == nil || !strings.Contains(err.Error(), "another program uses port") {
		t.Errorf("Start: %v", err)
	}
}

// machine is a computer on which the sandbox of Forgejo runs, until it is removed.
type machine struct {
	shared.Sandboxes
	removed bool
}

func (m *machine) List(context.Context) ([]shared.MadeSandbox, error) {
	if m.removed {
		return nil, nil
	}
	return []shared.MadeSandbox{{Name: "forgejo", Running: true}}, nil
}
func (m *machine) Run(context.Context, string, shared.SandboxCommand) error { return nil }
func (m *machine) Stop(context.Context, string) error                       { return nil }
func (m *machine) Remove(context.Context, string) error {
	m.removed = true
	return nil
}

// Forgejo ends with the last qbs, whenever that one ends: also one that ran already, such as
// after a crash, and that the qbs was stopped before it could look at.
func TestForgejoEndsWithTheLastQbs(t *testing.T) {
	answers := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer answers.Close()
	dir := t.TempDir()
	saved := filepath.Join(dir, "data")
	if err := os.Mkdir(saved, 0o700); err != nil {
		t.Fatal(err)
	}
	account := fmt.Sprintf(`{"port":%d,"user":"me","password":"secret"}`, answers.Listener.Addr().(*net.TCPAddr).Port)
	for name, text := range map[string]string{"account.json": account, "disk.raw": ""} {
		if err := os.WriteFile(filepath.Join(saved, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	one := &machine{}
	if err := (&data.Server{Sandboxes: one, Dir: dir}).Leave(t.Context()); err != nil || !one.removed {
		t.Errorf("one that no qbs uses goes on: %v", err)
	}

	two := &machine{}
	using, ending := &data.Server{Sandboxes: two, Dir: dir}, &data.Server{Sandboxes: two, Dir: dir}
	if err := using.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := ending.Leave(t.Context()); err != nil || two.removed {
		t.Errorf("it was ended under another qbs: %v", err)
	}
	if err := using.Leave(t.Context()); err != nil || !two.removed {
		t.Errorf("the last one left it running: %v", err)
	}

	// Where none was set up, nothing is made and no sandbox is asked about.
	empty := filepath.Join(t.TempDir(), "forgejo")
	if err := (&data.Server{Dir: empty}).Leave(t.Context()); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(empty); err == nil {
		t.Error("a folder for Forgejo was made")
	}
}
