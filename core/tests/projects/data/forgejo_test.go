package data_test

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/apourman/qbs/core/projects/data"
)

// Forgejo sends a name a repository had before it was renamed or moved on to where it
// is now. Such a name is free. Any other redirect means that something else answers.
func TestForgejoRepositoryThatMovedLeavesItsNameFree(t *testing.T) {
	for name, c := range map[string]struct {
		location string
		free     bool
	}{
		"renamed":        {"/api/v1/repos/me/recipes", true},
		"moved away":     {"/api/v1/repos/crew/recipe-box", true},
		"sent elsewhere": {"/login", false},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked = append(asked, r.URL.Path)
				if r.URL.Path == "/api/v1/user" {
					io.WriteString(w, `{"login": "me"}`)
					return
				}
				http.Redirect(w, r, c.location, http.StatusMovedPermanently)
			}))
			defer server.Close()

			dir := t.TempDir()
			token := filepath.Join(dir, "token")
			config := filepath.Join(dir, "gitconfig")
			if err := os.WriteFile(token, []byte("secret\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(config, []byte("[forgejo]\n\turl = "+server.URL+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_CONFIG_GLOBAL", config)

			_, err := data.Forgejo{TokenFile: token, WithoutSSH: func(string) bool { return false }}.Repository("recipe-box")
			if err == nil || errors.Is(err, fs.ErrNotExist) != c.free {
				t.Errorf("Repository: %v, want the name free: %v", err, c.free)
			}
			// The token goes nowhere the redirect points.
			if want := []string{"/api/v1/user", "/api/v1/repos/me/recipe-box"}; !slices.Equal(asked, want) {
				t.Errorf("asked %q, want %q", asked, want)
			}
		})
	}
}

// Where the one that comes with qbs does not answer, another program may, and gets no token.
// A project takes an empty repository of its name, and with it what arrives there later.
func TestForgejoRepositoryForNotesIsNotAnEmptyOne(t *testing.T) {
	description := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/user" {
			io.WriteString(w, `{"login": "me"}`)
			return
		}
		fmt.Fprintf(w, `{"full_name": "me/qbs-notes", "private": true, "empty": true, "description": %q}`, description)
	}))
	defer server.Close()
	dir := t.TempDir()
	token, config := filepath.Join(dir, "token"), filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(token, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("[forgejo]\n\turl = "+server.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", config)

	for about, empty := range map[string]bool{"Keeps our recipes.": true, "Your notes, saved by qbs. Each branch has those of one project.": false} {
		description = about
		found, err := data.Forgejo{TokenFile: token}.Repository("qbs-notes")
		if err != nil || found.Empty != empty {
			t.Errorf("%q: empty is %v, %v, want %v", about, found.Empty, err, empty)
		}
	}
}

func TestForgejoThatIsAbsentIsSentNoToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("it was asked") }))
	defer server.Close()
	dir := t.TempDir()
	token, config := filepath.Join(dir, "token"), filepath.Join(dir, "gitconfig")
	if err := errors.Join(os.WriteFile(token, []byte("secret\n"), 0o600), os.WriteFile(config, []byte("[forgejo]\n\turl = "+server.URL+"\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	absent := func(address string) bool { return address == server.URL }
	if _, err := (data.Forgejo{TokenFile: token, Absent: absent}).Account(); err == nil {
		t.Error("it answered")
	}
}
