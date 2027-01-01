package data_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/projects/data"
	"github.com/apourman/qbs/core/projects/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// What a project's own Git settings name hears nothing when qbs signs in for it, and the code goes
// where it belongs.
func TestAProjectsGitSettingsLeadNoKeyElsewhere(t *testing.T) {
	const address, elsewhere, script = "<address>", "<elsewhere>", "<script>"
	for name, settings := range map[string]map[string]string{
		"a proxy":                      {"remote.origin.proxy": elsewhere},
		"a proxy for the address":      {"remote." + address + "/me/box.git.proxy": elsewhere, "http." + address + "/me/.proxy": elsewhere},
		"another address to push to":   {"remote.origin.pushurl": elsewhere + "/me/box.git"},
		"another place of its address": {"remote." + address + "/me/box.git.url": elsewhere + "/me/box.git"},
		"another address in its place": {"url." + elsewhere + "/.insteadOf": address + "/"},
		"a program for SSH":            {"url.ssh://git@elsewhere.invalid/.insteadOf": address + "/", "core.sshCommand": script},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFleet(t)
			astray := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("%s %s was asked for elsewhere, signed in with %q", r.Method, r.URL, r.Header.Get("Authorization"))
				http.Error(w, "no", http.StatusBadGateway)
			}))
			defer astray.Close()
			ran := f.Path("ran")
			names := strings.NewReplacer(address, f.URL, elsewhere, astray.URL,
				script, "'"+filepath.ToSlash(machine.Script(t, f.Path("bin", "ssh-own"), "#!/bin/sh\nenv >>'"+filepath.ToSlash(ran)+"'\nexit 1\n"))+"'")
			t.Setenv("GIT_SSH_COMMAND", "") // go test sets it
			_ = os.Unsetenv("GIT_SSH_COMMAND")
			defer func() {
				if said, err := os.ReadFile(ran); err == nil {
					t.Errorf("it ran what the project names, with\n%s", said)
				}
			}()
			f.commit(map[string]string{"README.md": "# Box"})
			for key, value := range settings {
				machine.Git(t, f.dir, "config", names.Replace(key), names.Replace(value))
			}
			made, err := f.forgejo.Create("box", "A box.")
			if err != nil {
				t.Fatal(err)
			}
			if err := f.forgejo.Push(f.dir, made); err != nil || !f.arrived() {
				t.Errorf("a new project: %v", err)
			}
			f.commit(map[string]string{"README.md": "# Box\n\nIt holds things."})
			if _, err := f.forgejo.Send(f.dir, made, []string{"main"}, domain.AllTags, func(domain.Sending) bool { return true }); err != nil || !f.arrived() {
				t.Errorf("sending what is new: %v", err)
			}
			// Somebody else adds to it.
			bare := f.Path("forge", "me", "box.git")
			later := strings.TrimSpace(machine.Git(t, bare, "commit-tree", "-p", "main", "-m", "feat: from elsewhere", "main^{tree}"))
			machine.Git(t, bare, "update-ref", "refs/heads/main", later)
			if err := (data.CodeServers{Forgejo: f.forgejo}).Fetch(f.dir, f.URL+"/me/box.git", true); err != nil {
				t.Errorf("getting what is new: %v", err)
			}
			if got := strings.TrimSpace(machine.Git(t, f.dir, "log", "-1", "--format=%H", "origin/main")); got != later {
				t.Errorf("the project knows %s, not %s", got, later)
			}
		})
	}
}

// A project knows afterwards what a push of its own would have it know, of each branch that went, and
// the user's settings for its folder count.
func TestAProjectKnowsWhatQbsSentForIt(t *testing.T) {
	f := newFleet(t)
	f.write(f.Path("work"), "[branch]\n\tautoSetupRebase = always\n")
	f.write(f.Path(".gitconfig"), f.Read(".gitconfig")+"[fetch]\n\tprune = true\n[includeIf \"gitdir:"+filepath.ToSlash(f.Path("repos"))+"/\"]\n\tpath = work\n")
	git := func(dir string, args ...string) string {
		t.Helper()
		return strings.TrimSpace(machine.Git(t, dir, args...))
	}
	bare := f.Path("forge", "me", "box.git")
	f.commit(map[string]string{"README.md": "# Box"})
	f.commit(map[string]string{"README.md": "# Box\n\nIt holds things."})
	git(f.dir, "branch", "next")
	git(f.dir, "tag", "-am", "The first", "v1")
	git(f.dir, "tag", "loose")
	made, err := f.forgejo.Create("box", "A box.")
	if err != nil {
		t.Fatal(err)
	}
	send := func(tags domain.Tags, branches ...string) error {
		_, err := f.forgejo.Send(f.dir, made, branches, tags, func(domain.Sending) bool { return true })
		return err
	}
	if err := send(domain.ReachedTags, "main", "next"); err != nil {
		t.Fatal(err)
	}
	if got := git(bare, "for-each-ref", "--format=%(refname)"); got != "refs/heads/main\nrefs/heads/next\nrefs/tags/v1" {
		t.Errorf("Forgejo has\n%s", got)
	}

	// Somebody else added to next, so only main can go.
	later := git(bare, "commit-tree", "-p", "next", "-m", "feat: from elsewhere", "next^{tree}")
	git(bare, "update-ref", "refs/heads/next", later)
	was := git(f.dir, "rev-parse", "next")
	f.commit(map[string]string{"README.md": "# The box"})
	git(f.dir, "update-ref", "refs/heads/next", "main")
	git(f.dir, "branch", "--unset-upstream", "next")
	if err := send(domain.NoTags, "main", "next"); err == nil || !strings.Contains(err.Error(), "[rejected]") || strings.Contains(err.Error(), machine.ForgejoToken) {
		t.Errorf("a branch that has more there: %v", err)
	}
	if got := git(f.dir, "for-each-ref", "--format=%(refname) %(objectname)", "refs/remotes"); got != "refs/remotes/origin/main "+git(f.dir, "rev-parse", "main")+"\nrefs/remotes/origin/next "+was {
		t.Errorf("the project knows\n%s", got)
	}
	settings := f.Read("repos", "box", ".git", "config")
	for _, want := range []string{"[branch \"main\"]", "merge = refs/heads/main", "remote = origin", "rebase = true"} {
		if !strings.Contains(settings, want) {
			t.Errorf("the project's settings lack %s:\n%s", want, settings)
		}
	}
	if strings.Contains(settings, "merge = refs/heads/next") {
		t.Errorf("next, which was not sent, goes there:\n%s", settings)
	}

	// The same when it is got, also for a branch that is gone there.
	git(bare, "branch", "-D", "main")
	if err := (data.CodeServers{Forgejo: f.forgejo}).Fetch(f.dir, f.URL+"/me/box.git", false); err != nil {
		t.Error(err)
	}
	if got := git(f.dir, "for-each-ref", "--format=%(refname) %(objectname)", "refs/remotes"); got != "refs/remotes/origin/next "+later {
		t.Errorf("after getting it, the project knows\n%s", got)
	}
	if left, _ := filepath.Glob(filepath.Join(f.dir, ".git", "qbs-*")); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}

	// A project with only a part of its history, in a worktree of it.
	git(bare, "update-ref", "refs/heads/main", later)
	part, tree := f.Path("repos", "part"), f.Path("repos", "tree")
	git(f.Home, "clone", "-q", "--depth=1", "file://"+filepath.ToSlash(bare), part)
	git(part, "worktree", "add", "-q", "-b", "more", tree)
	git(tree, "commit", "-q", "--allow-empty", "-m", "feat: more")
	if _, err := f.forgejo.Send(tree, made, []string{"more"}, domain.NoTags, func(domain.Sending) bool { return true }); err != nil {
		t.Error(err)
	}
	if got := git(bare, "log", "--format=%s", "more"); got != "feat: more\nfeat: from elsewhere\nchore: change it\nchore: change it" {
		t.Errorf("Forgejo has\n%s", got)
	}
}
