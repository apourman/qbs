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
