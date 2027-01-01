package data_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/projects/data"
	"github.com/apourman/qbs/core/projects/domain"
	"github.com/apourman/qbs/core/projects/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func all(domain.Sending) bool { return true }

// git is what Git says in dir.
func (f *fleet) git(dir string, args ...string) string {
	f.T.Helper()
	return strings.TrimSpace(machine.Git(f.T, dir, args...))
}

func (f *fleet) bare() string { return f.Path("forge", "me", "box.git") }

// add has somebody else add a commit to branch in Forgejo.
func (f *fleet) add(branch string) (commit string) {
	f.T.Helper()
	commit = f.git(f.bare(), "commit-tree", "-p", branch, "-m", "feat: from elsewhere", branch+"^{tree}")
	f.git(f.bare(), "update-ref", "refs/heads/"+branch, commit)
	return commit
}

// Where qbs signs in, all of the user's own Git settings count, also those for some projects only, and
// none of the project's.
func TestOnlyTheUsersGitSettingsCountWhereQbsSignsIn(t *testing.T) {
	const address, other, script = "<address>", "<other>", "<script>"
	settings := map[string]map[string]string{
		"a proxy":                      {"remote.origin.proxy": other},
		"a proxy for the address":      {"remote." + address + "/me/box.git.proxy": other, "http." + address + "/me/.proxy": other},
		"another address to push to":   {"remote.origin.pushurl": other + "/me/box.git"},
		"another place of its address": {"remote." + address + "/me/box.git.url": other + "/me/box.git"},
		"another address in its place": {"url." + other + "/.insteadOf": address + "/"},
		"a program for SSH":            {"url.ssh://git@elsewhere.invalid/.insteadOf": address + "/", "core.sshCommand": script},
	}
	for way, does := range map[string]func(f *fleet, box domain.Repository) error{
		"a new project": func(f *fleet, box domain.Repository) error {
			f.commit(map[string]string{"README.md": f.T.Name()})
			return f.forgejo.Push(f.dir, box)
		},
		"sending": func(f *fleet, box domain.Repository) error {
			f.commit(map[string]string{"README.md": f.T.Name()})
			_, err := f.forgejo.Send(f.dir, box, []string{"main"}, domain.AllTags, all)
			return err
		},
		"getting": func(f *fleet, _ domain.Repository) error {
			f.add("main")
			return data.CodeServers{Forgejo: f.forgejo}.Fetch(f.dir, f.URL+"/me/box.git", true)
		},
	} {
		t.Run(way, func(t *testing.T) {
			f := newFleet(t)
			astray := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				f.T.Errorf("another server was asked %s %s, signed in with %q", r.Method, r.URL, r.Header.Get("Authorization"))
				http.Error(w, "no", http.StatusBadGateway)
			}))
			defer astray.Close()
			ran := f.Path("ran")
			names := strings.NewReplacer(address, f.URL, other, astray.URL,
				script, "'"+filepath.ToSlash(machine.Script(t, f.Path("bin", "ssh-own"), "#!/bin/sh\nenv >>'"+filepath.ToSlash(ran)+"'\nexit 1\n"))+"'")
			t.Setenv("GIT_SSH_COMMAND", "") // go test sets it
			_ = os.Unsetenv("GIT_SSH_COMMAND")
			t.Setenv("no_proxy", "")
			t.Setenv("NO_PROXY", "")

			f.commit(map[string]string{"README.md": "# Box"})
			box, err := f.forgejo.Create("box", "A box.")
			if err != nil {
				t.Fatal(err)
			}
			f.git(f.dir, "push", "-q", f.bare(), "main")
			f.git(f.dir, "remote", "add", "origin", box.Address)
			own := f.Read(".gitconfig")
			for name, when := range map[string]string{"X-Folder": "gitdir:" + filepath.ToSlash(f.Path("repos")) + "/", "X-Branch": "onbranch:main", "X-Server": "hasconfig:remote.*.url:" + f.URL + "/**"} {
				f.write(f.Path(name), "[http]\n\textraHeader = "+name+": mine\n")
				own += "[includeIf \"" + when + "\"]\n\tpath = " + name + "\n"
			}
			f.write(f.Path(".gitconfig"), own)
			f.meanwhile = func(r *http.Request) {
				for _, name := range []string{"X-Folder", "X-Branch", "X-Server"} {
					if strings.Contains(r.URL.Path, "/git-") && r.Header.Get(name) != "mine" {
						f.T.Errorf("%s came without the user's own setting for %s", r.URL, name)
					}
				}
			}
			for name, theirs := range settings {
				t.Run(name, func(t *testing.T) {
					defer func(t *testing.T) { f.T = t }(f.T)
					f.T = t
					for key, value := range theirs {
						f.git(f.dir, "config", names.Replace(key), names.Replace(value))
						defer f.git(f.dir, "config", "--unset", names.Replace(key))
					}
					if err := does(f, box); err != nil {
						t.Error(err)
					}
					if said, err := os.ReadFile(ran); err == nil {
						t.Errorf("it ran what the project names, with\n%s", said)
						_ = os.Remove(ran)
					}
					there, known := f.git(f.bare(), "rev-parse", "main"), f.git(f.dir, "rev-parse", "origin/main")
					if known != there || way != "getting" && !f.arrived() {
						t.Errorf("Forgejo has %s, and the project knows %s", there, known)
					}
				})
			}
		})
	}
}

// A look at a server is for no project, wherever the folder for temporary files is.
func TestALookAtAServerUsesNoProjectsSettings(t *testing.T) {
	f := newFleet(t)
	f.commit(map[string]string{"README.md": "# Box"})
	if _, err := f.forgejo.Create("box", "A box."); err != nil {
		t.Fatal(err)
	}
	f.git(f.dir, "push", "-q", f.bare(), "main")
	f.git(f.dir, "config", "url.http://elsewhere.invalid/.insteadOf", f.URL+"/")
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, f.dir)
	}
	heads, err := (data.CodeServers{Forgejo: f.forgejo}).Heads(f.URL + "/me/box.git")
	if head := f.git(f.dir, "rev-parse", "HEAD"); err != nil || heads.Usual != "main" || heads.Commits["main"] != head {
		t.Errorf("%+v, %v, not %s", heads, err, head)
	}
}

// A project knows afterwards what a push of its own would have it know, of each branch that went.
func TestAProjectKnowsWhatQbsSentForIt(t *testing.T) {
	f := newFleet(t)
	f.write(f.Path("work"), "[branch]\n\tautoSetupRebase = always\n")
	f.write(f.Path(".gitconfig"), f.Read(".gitconfig")+"[fetch]\n\tprune = true\n[includeIf \"gitdir:"+filepath.ToSlash(f.Path("repos"))+"/\"]\n\tpath = work\n")
	f.commit(map[string]string{"README.md": "# Box"})
	f.commit(map[string]string{"README.md": "# Box\n\nIt holds things."})
	f.git(f.dir, "branch", "next")
	f.git(f.dir, "tag", "-am", "The first", "v1")
	f.git(f.dir, "tag", "loose")
	box, err := f.forgejo.Create("box", "A box.")
	if err != nil {
		t.Fatal(err)
	}
	knows := func(when, want string) {
		t.Helper()
		if got := f.git(f.dir, "for-each-ref", "--format=%(refname:lstrip=2) %(objectname)", "refs/remotes"); got != want {
			t.Errorf("%s the project knows\n%s\nnot\n%s", when, got, want)
		}
	}
	first := f.git(f.dir, "rev-parse", "main")
	if _, err := f.forgejo.Send(f.dir, box, []string{"main", "next"}, domain.ReachedTags, all); err != nil {
		t.Fatal(err)
	}
	knows("at first", "origin/main "+first+"\norigin/next "+first)
	if got := f.git(f.bare(), "for-each-ref", "--format=%(refname)"); got != "refs/heads/main\nrefs/heads/next\nrefs/tags/v1" {
		t.Errorf("Forgejo has\n%s", got)
	}
	f.git(f.dir, "remote", "add", "origin", box.Address)
	f.git(f.dir, "remote", "set-head", "origin", "main")
	if got := f.git(f.dir, "status", "-sb"); got != "## main...origin/main" {
		t.Errorf("git status says %s", got)
	}

	// Somebody else added to next, so only main can go.
	later := f.add("next")
	f.commit(map[string]string{"README.md": "# The box"})
	f.git(f.dir, "update-ref", "refs/heads/next", "main")
	f.git(f.dir, "branch", "--unset-upstream", "next")
	if _, err := f.forgejo.Send(f.dir, box, []string{"main", "next"}, domain.NoTags, all); err == nil || !strings.Contains(err.Error(), "! [rejected]") || strings.Contains(err.Error(), machine.ForgejoToken) {
		t.Errorf("a branch that has more there: %v", err)
	}
	second := f.git(f.dir, "rev-parse", "main")
	knows("after one was refused,", "origin/HEAD "+second+"\norigin/main "+second+"\norigin/next "+first)
	goes := strings.Split(f.git(f.dir, "config", "--get-regexp", `^branch\..*\.(remote|merge|rebase)$`), "\n")
	slices.Sort(goes)
	if want := []string{"branch.main.merge refs/heads/main", "branch.main.rebase true", "branch.main.remote origin", "branch.next.rebase true"}; !slices.Equal(goes, want) {
		t.Errorf("the branches go to\n%q\nnot\n%q", goes, want)
	}

	// The same when it is got, also for a branch that gave its name to a folder of branches there. A
	// tag that only the project has stays.
	f.git(f.bare(), "tag", "-am", "The second", "v2", later)
	f.git(f.bare(), "branch", "-D", "main")
	f.git(f.bare(), "update-ref", "refs/heads/main/more", later)
	f.git(f.dir, "remote", "set-head", "origin", "--delete")
	if err := (data.CodeServers{Forgejo: f.forgejo}).Fetch(f.dir, f.URL+"/me/box.git", true); err != nil {
		t.Error(err)
	}
	knows("after getting it,", "origin/main/more "+later+"\norigin/next "+later)
	if got := f.git(f.dir, "tag"); got != "loose\nv1\nv2" {
		t.Errorf("the project has the tags\n%s", got)
	}
	if left, _ := filepath.Glob(filepath.Join(f.dir, ".git", "qbs-*")); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}

// What the user does in a project while qbs sends or gets it is as they did it.
func TestWhatIsDoneInAProjectMeanwhileStays(t *testing.T) {
	for way, does := range map[string]func(f *fleet, box domain.Repository) error{
		"sending": func(f *fleet, box domain.Repository) error {
			_, err := f.forgejo.Send(f.dir, box, []string{"main", "next"}, domain.AllTags, all)
			return err
		},
		"getting": func(f *fleet, _ domain.Repository) error {
			return data.CodeServers{Forgejo: f.forgejo}.Fetch(f.dir, f.URL+"/me/box.git", true)
		},
	} {
		t.Run(way, func(t *testing.T) {
			f := newFleet(t)
			f.write(f.Path(".gitconfig"), f.Read(".gitconfig")+"[fetch]\n\tprune = true\n[gc]\n\tpruneExpire = now\n")
			f.commit(map[string]string{"README.md": "# Box"})
			for _, branch := range []string{"next", "old", "left"} {
				f.git(f.dir, "branch", branch)
			}
			box, err := f.forgejo.Create("box", "A box.")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.forgejo.Send(f.dir, box, []string{"main", "next", "old", "left"}, domain.NoTags, all); err != nil {
				t.Fatal(err)
			}
			first := f.git(f.dir, "rev-parse", "main")
			f.commit(map[string]string{"README.md": "# The box"})
			if way == "getting" {
				f.git(f.bare(), "branch", "-D", "old", "left")
				f.git(f.bare(), "tag", "coming", f.add("main"))
				f.git(f.bare(), "tag", "more", f.add("next"))
			}
			began := 0
			f.meanwhile = func(r *http.Request) {
				if r.Method != "POST" || !strings.Contains(r.URL.Path, "/git-") {
					return
				}
				if began++; began > 1 {
					return
				}
				f.commit(map[string]string{"README.md": "# My box"})
				mine := f.git(f.dir, "rev-parse", "main")
				f.git(f.dir, "branch", "mine")
				f.git(f.dir, "tag", "coming")
				f.git(f.dir, "branch", "-D", "old")
				f.git(f.dir, "update-ref", "refs/remotes/origin/main", mine)
				f.git(f.dir, "update-ref", "refs/remotes/origin/old", mine)
				f.git(f.dir, "gc", "-q")
			}
			if err := does(f, box); err != nil || began == 0 {
				t.Error(began, err)
			}
			mine := f.git(f.dir, "rev-parse", "HEAD")
			want := "heads/left " + first + "\nheads/main " + mine + "\nheads/mine " + mine + "\nheads/next " + first + "\n"
			if way == "sending" {
				want += "remotes/origin/left " + first + "\n"
			}
			want += "remotes/origin/main " + mine + "\nremotes/origin/next " + f.git(f.bare(), "rev-parse", "next") + "\nremotes/origin/old " + mine + "\ntags/coming " + mine
			if way == "getting" {
				want += "\ntags/more " + f.git(f.bare(), "rev-parse", "next")
			}
			if got := f.git(f.dir, "for-each-ref", "--format=%(refname:lstrip=1) %(objectname)"); got != want {
				t.Errorf("the project has\n%s\nnot\n%s", got, want)
			}
			f.git(f.dir, "fsck", "--strict")
		})
	}
}

// When qbs cannot read what Git wrote, or only a part of it, the project loses nothing.
func TestAProjectLosesNothingWhenWhatGitWroteCannotBeRead(t *testing.T) {
	for what, text := range map[string]string{"packed-refs": "no such line", "refs/remotes/origin/main": "", "refs/remotes/origin/next": ""} {
		t.Run(what, func(t *testing.T) {
			f := newFleet(t)
			f.write(f.Path(".gitconfig"), f.Read(".gitconfig")+"[fetch]\n\tprune = true\n")
			f.commit(map[string]string{"README.md": "# Box"})
			f.git(f.dir, "branch", "next")
			f.git(f.dir, "tag", "v1")
			box, err := f.forgejo.Create("box", "A box.")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.forgejo.Send(f.dir, box, []string{"main", "next"}, domain.AllTags, all); err != nil {
				t.Fatal(err)
			}
			has := func() string { return f.git(f.dir, "for-each-ref") }
			before := has()
			f.add("main")
			f.meanwhile = func(r *http.Request) {
				if r.Method != "POST" {
					return
				}
				made, _ := filepath.Glob(filepath.Join(f.dir, ".git", "qbs-between-*"))
				if len(made) != 1 {
					t.Errorf("there are %q", made)
					return
				}
				f.write(filepath.Join(made[0], filepath.FromSlash(what)), text)
			}
			err = data.CodeServers{Forgejo: f.forgejo}.Fetch(f.dir, f.URL+"/me/box.git", true)
			if now := has(); err == nil || now != before {
				t.Errorf("%v\nthe project had\n%s\nand has\n%s", err, before, now)
			}
		})
	}
}

// A push that arrived counts, also when the project cannot be told of it. The next one tells it.
func TestAPushCountsWhenTheProjectCannotBeTold(t *testing.T) {
	for what, lock := range map[string]string{"what origin has": "refs/remotes/origin/main.lock", "where main goes": "config.lock"} {
		t.Run(what, func(t *testing.T) {
			f := newFleet(t)
			lock := filepath.Join(f.dir, ".git", filepath.FromSlash(lock))
			held := func(push func() error) {
				t.Helper()
				f.write(lock, "")
				if err := push(); err != nil || !f.arrived() {
					t.Errorf("the push counts as failed: %v", err)
				}
				if err := os.Remove(lock); err != nil {
					t.Fatal(err)
				}
			}
			told := func() {
				t.Helper()
				if left, err := f.save(); err != nil || left != (domain.LargeLeft{}) {
					t.Errorf("the next one: %+v, %v", left, err)
				}
				if got := f.git(f.dir, "status", "-sb"); got != "## main...origin/main" {
					t.Errorf("git status says %s", got)
				}
				if got, want := f.git(f.dir, "rev-parse", "origin/next"), f.git(f.bare(), "rev-parse", "next"); got != want {
					t.Errorf("the project knows next at %s, not %s", got, want)
				}
			}
			f.commit(map[string]string{"README.md": "# Box"})
			f.git(f.dir, "branch", "next")
			f.commit(map[string]string{"README.md": "# Box\n\nIt holds things."})
			if what == "what origin has" {
				held(func() error { _, err := f.save(); return err })
				if got := f.git(f.dir, "for-each-ref", "--format=%(refname)", "refs/remotes"); got != "refs/remotes/origin/next" {
					t.Errorf("with main held the project knows %q", got)
				}
				if got := f.git(f.dir, "remote"); got != "origin" {
					t.Errorf("it has the remotes %q", got)
				}
			}
			told()

			f.commit(map[string]string{"README.md": "# The box"})
			f.git(f.dir, "branch", "--unset-upstream")
			f.forgejo.SignsIn = false // that would need the settings too
			held(func() error { _, err := f.save(); return err })
			told()
		})
	}
	t.Run("a new project", func(t *testing.T) {
		f := newFleet(t)
		f.commit(map[string]string{"README.md": "# Box"})
		box, err := f.forgejo.Create("box", "A box.")
		if err != nil {
			t.Fatal(err)
		}
		f.write(filepath.Join(f.dir, ".git", "refs", "remotes", "origin", "main.lock"), "")
		if err := f.forgejo.Push(f.dir, box); err != nil || !f.arrived() {
			t.Errorf("the push counts as failed: %v", err)
		}
	})
}

// Projects that Git keeps in other ways go as any other, and Git in them goes on from there.
func TestProjectsThatGitKeepsInOtherWaysAreSaved(t *testing.T) {
	f := newFleet(t)
	f.write(f.Path("on-main"), "[http]\n\textraHeader = X-Branch: main\n")
	f.write(f.Path(".gitconfig"), f.Read(".gitconfig")+"[includeIf \"onbranch:main\"]\n\tpath = on-main\n")
	f.meanwhile = func(r *http.Request) {
		if strings.Contains(r.URL.Path, "/git-") && r.Header.Get("X-Branch") != "main" {
			f.T.Errorf("%s came without the user's own setting for the branch", r.URL)
		}
	}
	box := func(args ...string) string {
		t.Helper()
		if err := os.RemoveAll(f.bare()); err != nil {
			t.Fatal(err)
		}
		f.git(f.Home, append([]string{"init", "-q", "--bare", "-b", "main", f.bare()}, args...)...)
		return "file://" + filepath.ToSlash(f.bare())
	}
	commit := func(dir, text string) {
		t.Helper()
		f.write(filepath.Join(dir, "README.md"), text)
		f.git(dir, "add", ".")
		f.git(dir, "commit", "-qm", "docs: "+text)
	}
	made := func(args ...string) func(t *testing.T, dir string) string {
		return func(t *testing.T, dir string) string {
			if said, err := exec.Command("git", append([]string{"init", "-q", "-b", "main", dir}, args...)...).CombinedOutput(); err != nil {
				t.Skipf("this Git cannot: %s", said)
			}
			commit(dir, "one")
			return dir
		}
	}
	cloned := func(args ...string) func(t *testing.T, dir string) string {
		return func(t *testing.T, dir string) string {
			from := box()
			f.git(f.bare(), "config", "uploadpack.allowFilter", "true")
			f.git(f.Home, "clone", "-q", from, dir+"-first")
			commit(dir+"-first", "one")
			commit(dir+"-first", "two")
			f.git(dir+"-first", "push", "-q", "origin", "main")
			f.git(f.Home, append([]string{"clone", "-q", from, dir}, args...)...)
			f.git(dir, "remote", "set-url", "origin", f.URL+"/me/box.git")
			return dir
		}
	}
	for name, project := range map[string]func(t *testing.T, dir string) string{
		"SHA-256": func(t *testing.T, dir string) string {
			box("--object-format=sha256")
			return made("--object-format=sha256")(t, dir)
		},
		"reftable":                   made("--ref-format=reftable"),
		"with .git elsewhere":        made("--separate-git-dir=" + f.Path("apart of it")),
		"a part of its history":      cloned("--depth=1"),
		"a part of its files at Git": cloned("--filter=blob:none", "--no-checkout"),
		"a worktree": func(t *testing.T, dir string) string {
			tree := dir + "-tree"
			f.git(made()(t, dir), "worktree", "add", "-q", "--detach", tree)
			f.git(dir, "checkout", "-q", "-b", "other")
			f.git(tree, "checkout", "-q", "main")
			return tree
		},
	} {
		t.Run(name, func(t *testing.T) {
			defer func(t *testing.T) { f.T = t }(f.T)
			f.T = t
			box()
			dir := project(t, f.Path("repos", "x "+name+" é 日本 %d"))
			if strings.HasPrefix(name, "a part of its files") {
				// Git gets what the project lacks from its own origin, as the user signs in there.
				f.write(f.Path(".gitconfig"), f.Read(".gitconfig")+"[credential \""+f.URL+"\"]\n\thelper = \"!f() { echo username=me; echo password="+machine.ForgejoToken+"; }; f\"\n")
				if lacks := f.git(dir, "rev-list", "--objects", "--all", "--missing=print"); !strings.Contains(lacks, "?") {
					t.Fatalf("it lacks nothing:\n%s", lacks)
				}
			}
			commit(dir, "three")
			f.git(dir, "tag", "-am", "The third", "v3")
			save := func() {
				t.Helper()
				saved, err := usecases.NewSaveProjectUseCase(data.Checkout{}, f.forgejo, &data.Reports{}).Execute(usecases.SaveProjectInput{Dir: dir, Name: "box"})
				if err != nil || saved.Refusal != "" {
					t.Fatalf("%+v, %v", saved, err)
				}
				if got := f.git(dir, "status", "-sb"); got != "## main...origin/main" {
					t.Errorf("git status says %s", got)
				}
				if got, want := f.git(f.bare(), "rev-parse", "main", "v3"), f.git(dir, "rev-parse", "main", "v3"); got != want {
					t.Errorf("Forgejo has\n%s\nnot\n%s", got, want)
				}
				f.git(f.bare(), "fsck", "--strict", "--full")
			}
			save()
			commit(dir, "four")
			save()
			commit(dir, "five")
			f.git(dir, "push", "-q")
			f.add("main")
			f.git(dir, "pull", "-q")
			save()
		})
	}
}

// What a project lacks that has only a part of its files comes from where it came from, by the user's
// settings. Only what reads the files gets it.
func TestTheRestOfAProjectComesByTheUsersSettings(t *testing.T) {
	for _, from := range []string{"Forgejo", "GitHub"} {
		t.Run(from, func(t *testing.T) {
			f := newFleet(t)
			asked, signed, theirs, rest, remote := 0, 0, 0, f.URL+"/me/box.git", "origin"
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if asked++; r.Header.Get("Authorization") != "" {
					signed++
				}
				w.Header().Set("WWW-Authenticate", `Basic realm="another"`)
				http.Error(w, "sign in", http.StatusUnauthorized)
			}))
			defer other.Close()
			t.Setenv("no_proxy", "")
			t.Setenv("NO_PROXY", "")
			there := f.bare()
			if from == "GitHub" { // where the user's own Git signs in
				there, rest, remote = f.Path("github", "octo", "box"), "https://github.com/octo/box.git", "first"
				f.git(f.Home, "config", "--global", "credential.https://github.com.helper", "!gh auth git-credential")
			}
			f.git(f.Home, "init", "-q", "--bare", "-b", "main", there)
			f.git(there, "config", "uploadpack.allowFilter", "true")
			for _, text := range []string{"one", "two", "three"} {
				f.commit(map[string]string{"README.md": text, "ship.png": machine.Pointer(text)})
			}
			f.git(f.dir, "push", "-q", there, "main")
			part := f.Path("repos", "part")
			f.git(f.Home, "clone", "-q", "--filter=blob:none", "file://"+filepath.ToSlash(there), part)
			lacks := func() int {
				return strings.Count(f.git(part, "rev-list", "--objects", "--branches", "--missing=print"), "?")
			}
			had := lacks()
			f.git(part, "config", "remote.origin.url", rest)
			if from == "GitHub" {
				f.git(part, "remote", "rename", "origin", remote)
			} else { // as after saving it, Git signs in by itself
				f.git(part, "config", "credential."+f.URL+".helper", "!f() { echo username=me; echo password="+machine.ForgejoToken+"; }; f")
			}
			// What the project itself names has no part in it.
			f.git(part, "config", "remote."+remote+".proxy", other.URL)
			f.git(part, "config", "http."+strings.TrimSuffix(rest, "box.git")+".proxy", other.URL)
			f.meanwhile = func(*http.Request) { theirs++ }

			// A look at its commits gets nothing, also where a branch leads to one that is not here.
			f.write(filepath.Join(part, ".git", "refs", "remotes", "origin", "gone"), strings.Repeat("12", 20)+"\n")
			if holds, err := (data.Checkout{}).Holds(part, "main", strings.Repeat("34", 20)); holds || err != nil {
				t.Errorf("it holds what nobody has: %v", err)
			}
			_, _ = data.Checkout{}.Unsent(part, "main", "a worker")
			_, _, _ = data.Checkout{}.Branches(part)
			if had == 0 || lacks() != had || asked+theirs > 0 {
				t.Errorf("of %d files it lacks %d after a look, for which Forgejo was asked %d times and another server %d times, %d of them signed in", had, lacks(), theirs, asked, signed)
			}
			if err := os.Remove(filepath.Join(part, ".git", "refs", "remotes", "origin", "gone")); err != nil {
				t.Fatal(err)
			}

			f.git(part, "commit", "-q", "--allow-empty", "-m", "feat: more")
			saved, err := usecases.NewSaveProjectUseCase(data.Checkout{}, f.forgejo, &data.Reports{}).Execute(usecases.SaveProjectInput{Dir: part, Name: "box"})
			if err != nil || saved.Refusal != "" || saved.Left.All != 3 || asked > 0 {
				t.Errorf("saving it: %+v, %v, and another server was asked %d times, %d of them signed in", saved, err, asked, signed)
			}
			if lacks() != 0 || f.git(f.bare(), "rev-parse", "main") != f.git(part, "rev-parse", "main") {
				t.Errorf("it lacks %d of its files, and Forgejo has main at %s", lacks(), f.git(f.bare(), "rev-parse", "main"))
			}
			f.git(f.bare(), "fsck", "--strict", "--full")
		})
	}
}

// Git goes to no address for the rest of a project that qbs would not go to.
func TestTheRestOfAProjectComesFromNoOddAddress(t *testing.T) {
	f := newFleet(t)
	f.commit(map[string]string{"README.md": "# Box"})
	box, err := f.forgejo.Create("box", "A box.")
	if err != nil {
		t.Fatal(err)
	}
	from, part, ran := f.Path("first"), f.Path("repos", "part"), f.Path("ran")
	f.git(f.Home, "clone", "-q", "--bare", f.dir, from)
	f.git(from, "config", "uploadpack.allowFilter", "true")
	f.git(f.Home, "clone", "-q", "--no-checkout", "--filter=blob:none", "file://"+filepath.ToSlash(from), part)
	f.git(part, "config", "remote.origin.url", "ext::"+filepath.ToSlash(machine.Script(t, f.Path("bin", "own"), "#!/bin/sh\necho ran >'"+filepath.ToSlash(ran)+"'\n")))
	f.git(part, "config", "protocol.ext.allow", "always")
	if _, err := f.forgejo.Left(part, box); err == nil {
		t.Error("it says what is left of files that it cannot read")
	}
	if _, err := f.forgejo.Send(part, box, []string{"main"}, domain.AllTags, all); err == nil {
		t.Error("it was sent without its files")
	}
	if said, err := os.ReadFile(ran); err == nil {
		t.Errorf("the address of the project was run: %s", said)
	}
}

// A Forgejo can be under https, and below a path. That this computer trusts it is a setting of the user's.
func TestAForgejoUnderHTTPS(t *testing.T) {
	for _, path := range []string{"", "/code"} {
		t.Run("at /"+strings.TrimPrefix(path, "/"), func(t *testing.T) {
			var server *httptest.Server
			c := machine.New(t, func(forgejo http.Handler) string {
				server = httptest.NewTLSServer(http.StripPrefix(path, forgejo))
				t.Cleanup(server.Close)
				return server.URL + path
			})
			was := http.DefaultTransport
			http.DefaultTransport = server.Client().Transport
			t.Cleanup(func() { http.DefaultTransport = was })
			machine.Git(t, c.Home, "config", "--global", "http."+c.URL+".sslVerify", "false")
			if path != "" { // qbs leaves getting from there to the user's own Git
				machine.Git(t, c.Home, "config", "--global", "credential."+server.URL+".helper", "!f() { echo username=me; echo password="+machine.ForgejoToken+"; }; f")
			}
			dir, got, forgejo := c.Path("repos", "box"), c.Path("repos", "got"), data.Forgejo{TokenFile: c.Path(".config", "qbs", "forgejo-token"), SignsIn: true}
			for _, dir := range []string{dir, got} {
				machine.Git(t, c.Home, "init", "-q", "-b", "main", dir)
			}
			machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: start the project")
			box, err := forgejo.Create("box", "A box.")
			if err != nil || box.Address != c.URL+"/me/box.git" {
				t.Fatal(box, err)
			}
			if err := forgejo.Push(dir, box); err != nil {
				t.Fatal(err)
			}
			machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: more")
			if _, err := forgejo.Send(dir, box, []string{"main"}, domain.ReachedTags, all); err != nil {
				t.Fatal(err)
			}
			servers := data.CodeServers{Forgejo: forgejo}
			if heads, err := servers.Heads(box.Address); err != nil || len(heads.Commits) != 2 {
				t.Errorf("%+v, %v", heads, err)
			}
			if err := servers.Fetch(got, box.Address, true); err != nil {
				t.Fatal(err)
			}
			if there, here := machine.Git(t, got, "rev-parse", "origin/main"), machine.Git(t, dir, "rev-parse", "main"); there != here {
				t.Errorf("got %s, not %s", there, here)
			}
		})
	}
}
