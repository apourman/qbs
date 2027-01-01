package tests

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	making "github.com/apourman/qbs/core/projects/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// harbor is a project that is saved in a Forgejo, which has more of it since, and where a worker starts.
type harbor struct {
	*machine.Computer
	t             *testing.T
	project       lanes.Project
	code          *lanefiles.Code
	forgejo       projectfiles.Forgejo
	bare, newest  string
	astray        *httptest.Server
	asked, signed int // of astray, and how often with a key
	holds         func(r *http.Request)
}

func (h *harbor) git(dir string, args ...string) string {
	h.t.Helper()
	return strings.TrimSpace(machine.Git(h.t, dir, args...))
}

func (h *harbor) commit(text string) {
	h.t.Helper()
	for name, text := range map[string]string{"main.txt": text, text + ".txt": text} {
		if err := os.WriteFile(filepath.Join(h.project.Code, name), []byte(text), 0o600); err != nil {
			h.t.Fatal(err)
		}
	}
	h.git(h.project.Code, "add", ".")
	h.git(h.project.Code, "commit", "-qm", text)
}

func newHarbor(t *testing.T) *harbor {
	t.Helper()
	h := &harbor{t: t}
	h.Computer = machine.New(t, func(forgejo http.Handler) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if h.holds != nil {
				h.holds(r)
			}
			forgejo.ServeHTTP(w, r)
		}))
		t.Cleanup(server.Close)
		return server.URL
	})
	h.astray = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.asked++
		if r.Header.Get("Authorization")+r.Header.Get("Proxy-Authorization") != "" {
			h.signed++
		}
		if rest, ok := strings.CutPrefix(r.URL.Path, "/moved"); ok {
			http.Redirect(w, r, h.URL+rest+"?"+r.URL.RawQuery, http.StatusTemporaryRedirect)
			return
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="another"`)
		http.Error(w, "sign in", http.StatusUnauthorized)
	}))
	t.Cleanup(h.astray.Close)
	for _, name := range []string{"no_proxy", "NO_PROXY"} {
		t.Setenv(name, "")
	}
	t.Setenv("GIT_SSH_COMMAND", "") // go test sets it
	_ = os.Unsetenv("GIT_SSH_COMMAND")
	h.forgejo = projectfiles.Forgejo{TokenFile: h.Path(".config", "qbs", "forgejo-token"), SignsIn: true}
	h.project = lanes.Project{Name: "harbor", Code: h.Path("repos", "harbor")}
	h.code = &lanefiles.Code{Folder: &lanefiles.Folder{Dir: h.Path("lanes")}, Server: h.forgejo}
	h.git(h.Home, "init", "-q", "-b", "next", h.project.Code)
	h.commit("one")
	h.commit("two")
	h.save(h.project.Code)
	h.bare = h.Path("forge", "me", "harbor.git")
	h.newest = h.git(h.bare, "commit-tree", "-p", "next", "-m", "three", "next^{tree}")
	h.git(h.bare, "update-ref", "refs/heads/next", h.newest)
	h.git(h.bare, "update-ref", "refs/heads/feat/oil", h.newest)
	h.git(h.bare, "tag", "v3", h.newest)
	return h
}

func (h *harbor) save(dir string) {
	h.t.Helper()
	saved, err := making.NewSaveProjectUseCase(projectfiles.Checkout{}, h.forgejo, &projectfiles.Reports{}).Execute(making.SaveProjectInput{Dir: dir})
	if err != nil || saved.Refusal != "" {
		h.t.Fatalf("%+v, %v", saved, err)
	}
}

// starts has a worker start, and wants it to begin with the newest of Forgejo, or with what the computer knew.
func (h *harbor) starts(newest bool) {
	h.t.Helper()
	known := h.git(h.project.Code, "rev-parse", "origin/next")
	start, refusal, err := h.code.Newest(h.t.Context(), h.project)
	if newest {
		known = h.newest
	}
	if err != nil || refusal != "" || start.Commit != known || (start.Behind == "") != newest {
		h.t.Errorf("it starts from %+v, %q, %v, and not from %s", start, refusal, err, known)
	}
}

// Before a worker starts, qbs gets what is new in the user's Forgejo as it gets and sends everything there.
func TestAWorkerStartsFromWhatIsNewInForgejo(t *testing.T) {
	for name, settings := range map[string]struct {
		theirs map[string]string
		newest bool
	}{
		"as it is saved":               {nil, true},
		"a proxy":                      {map[string]string{"remote.origin.proxy": "<other>"}, true},
		"a proxy for the address":      {map[string]string{"http.<address>/me/.proxy": "<other>"}, true},
		"another address first":        {map[string]string{"remote.origin.url": "<other>/me/harbor.git"}, false},
		"another address in its place": {map[string]string{"url.<other>/me/harbor.git.insteadOf": "<address>/me/harbor.git", "url.<address>/me/harbor.git.insteadOf": "none"}, false},
		"one that leads on to it":      {map[string]string{"remote.origin.url": "<other>/moved/me/harbor.git"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarbor(t)
			fill := strings.NewReplacer("<address>", h.URL, "<other>", h.astray.URL)
			for key, value := range settings.theirs {
				h.git(h.project.Code, "config", "--replace-all", fill.Replace(key), fill.Replace(value))
			}
			if name == "another address first" {
				h.git(h.project.Code, "config", "--add", "remote.origin.url", h.URL+"/me/harbor.git")
			}
			h.Signed.Store(0)
			h.starts(settings.newest)
			if h.signed > 0 || settings.newest && h.asked > 0 {
				t.Errorf("another server was asked %d times, %d of them signed in", h.asked, h.signed)
			}
			if !settings.newest {
				if signed := h.Signed.Load(); signed > 0 || h.asked == 0 {
					t.Errorf("Forgejo was asked %d times, signed in, and the other one %d times", signed, h.asked)
				}
				return
			}
			// It knows what a git fetch of its own has it know, in newer versions of Git origin/HEAD too.
			own := h.Path("repos", "own")
			h.git(h.Home, "init", "-q", own)
			h.git(own, "remote", "add", "origin", h.bare)
			h.git(own, "fetch", "-q", "origin")
			knows := func(dir string) string {
				return h.git(dir, "for-each-ref", "--format=%(refname) %(objectname) %(symref)", "refs/remotes", "refs/tags")
			}
			if got, want := knows(h.project.Code), knows(own); got != want || !strings.Contains(got, "refs/remotes/origin/feat/oil") {
				t.Errorf("the project has\n%s\nnot\n%s", got, want)
			}
		})
	}
}

// What a project lacks that has only a part of its files comes in the same way.
func TestAWorkerStartsInAProjectWithAPartOfItsFiles(t *testing.T) {
	for _, from := range []string{"Forgejo", "another server"} {
		t.Run(from, func(t *testing.T) {
			h := newHarbor(t)
			h.git(h.bare, "config", "uploadpack.allowFilter", "true")
			address := h.git(h.project.Code, "remote", "get-url", "origin")
			h.project.Code = h.Path("repos", "part")
			h.git(h.Home, "clone", "-q", "--filter=blob:none", "-b", "next", "file://"+filepath.ToSlash(h.bare), h.project.Code)
			if from == "Forgejo" {
				h.git(h.project.Code, "config", "remote.origin.url", address)
				h.save(h.project.Code) // which has Git sign in there
			}
			h.git(h.project.Code, "config", "remote.origin.proxy", h.astray.URL)
			h.git(h.project.Code, "update-ref", "-d", "refs/remotes/origin/feat/oil")
			h.newest = h.git(h.bare, "commit-tree", "-p", "next", "-m", "four", "next~2^{tree}")
			h.git(h.bare, "update-ref", "refs/heads/next", h.newest)
			h.starts(true)
			var bundle bytes.Buffer
			if err := h.code.Pack(t.Context(), h.project, h.newest, &bundle); err != nil || bundle.Len() == 0 {
				t.Errorf("its worker gets %d bytes, %v", bundle.Len(), err)
			}
			if h.asked > 0 {
				t.Errorf("another server was asked %d times", h.asked)
			}
			if outline, err := h.code.Outline(t.Context(), h.project); err != nil || len(outline.Files) == 0 {
				t.Errorf("%+v, %v", outline, err)
			}
		})
	}
}

// A worker does not wait for a Forgejo that says nothing, once the user stops it, and starts without one.
func TestAWorkerStartsWithoutForgejo(t *testing.T) {
	h := newHarbor(t)
	h.holds = func(r *http.Request) { t.Errorf("one that is not there was asked %s", r.URL) }
	gone := h.forgejo
	gone.Absent = func(string) bool { return true }
	h.code.Server = gone
	h.starts(false)

	h.code.Server = h.forgejo
	ctx, stop := context.WithCancel(t.Context())
	over := make(chan struct{})
	h.holds = func(r *http.Request) {
		if strings.Contains(r.URL.Path, ".git/") {
			stop()
			<-over
		}
	}
	began := time.Now()
	if _, _, err := h.code.Newest(ctx, h.project); err == nil || time.Since(began) > machine.Patience/2 {
		t.Errorf("stopped, it says %v after %v", err, time.Since(began))
	}
	close(over)

	h.git(h.project.Code, "remote", "remove", "origin")
	if start, refusal, err := h.code.Newest(t.Context(), h.project); err != nil || refusal != "" || start.Behind != "" || start.Commit != h.git(h.project.Code, "rev-parse", "next") {
		t.Errorf("without an origin it starts from %+v, %q, %v", start, refusal, err)
	}
}
