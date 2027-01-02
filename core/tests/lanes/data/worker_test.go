// Package data_test runs workers with the stand-ins for msb and claude, over a real Git.
package data_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/lanes/data"
	"github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
	"github.com/apourman/qbs/tools/testkit/sandboxes"
)

// lane is a project with a code server, and what its workers run with.
type lane struct {
	*testing.T
	project domain.Project
	server  string
	home    string
	kept    *data.Folder
	shift   *data.Shift
	calls   *data.Calls
	code    *data.Code
	rooms   data.Rooms
	agent   data.Claude
}

func (l lane) git(dir string, args ...string) string {
	l.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		l.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (l lane) write(path, text string) {
	l.Helper()
	path = filepath.Join(l.project.Code, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		l.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		l.Fatal(err)
	}
}

// commit changes files on the branch next of the project and sends it to its code server.
func (l lane) commit(files map[string]string) {
	l.Helper()
	for path, text := range files {
		l.write(path, text)
	}
	l.git(l.project.Code, "add", "-A")
	l.git(l.project.Code, "commit", "-qm", "By hand")
	l.git(l.project.Code, "push", "-q", "origin", "next")
}

// links has the stand-in for a sandbox make links, as a real one does: the sh of Git for Windows
// makes copies unless it is told this. It skips the test where Windows lets this user make none.
func links(t *testing.T) {
	t.Helper()
	machine.Symlink(t, t.TempDir(), filepath.Join(t.TempDir(), "link"))
	t.Setenv("MSYS", "winsymlinks:native")
}

func newLane(t *testing.T) lane {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Sam\n\temail = sam@example.com\n[init]\n\tdefaultBranch = main\n[gc]\n\tauto = 0\n[maintenance]\n\tauto = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "sandboxes")
	sandboxes.StandIn(t, dir)
	size := func() (shared.SandboxSize, error) { return shared.UsualSandboxSize, nil }
	made := &files.Counted{Sandboxes: files.Microsandbox{Dir: dir}, Size: size, Closed: files.Closed{Home: home, Own: []string{dir}},
		Memory: func() (shared.ComputerMemory, error) {
			return shared.ComputerMemory{TotalMB: 64 << 10, FreeMB: 64 << 10}, nil
		}}
	signIns := data.SignIns{Dir: filepath.Join(home, "sign-ins")}
	kept := &data.Folder{Dir: filepath.Join(home, "lanes")}
	l := lane{T: t, home: home, server: filepath.Join(home, "server.git"), project: domain.Project{Name: "harbor", Code: filepath.Join(home, "repos", "harbor")},
		kept: kept, shift: &data.Shift{Workers: kept.Workers}, calls: &data.Calls{}, code: &data.Code{Folder: kept, Server: projectfiles.Forgejo{}}, rooms: data.Rooms{Sandboxes: made, SignIns: signIns, Size: size, Notes: notesOf(home), Kit: kit(home)}, agent: data.Claude{Sandboxes: made, SignIns: signIns}}
	if err := os.MkdirAll(l.project.Code, 0o755); err != nil {
		t.Fatal(err)
	}
	l.git(home, "init", "-q", "--bare", l.server)
	l.git(l.project.Code, "init", "-q")
	l.git(l.project.Code, "remote", "add", "origin", l.server)
	l.git(l.project.Code, "checkout", "-qb", "next")
	l.commit(map[string]string{"main.txt": "one\ntwo\nthree\n", ".gitignore": "built/\n"})
	l.signIn()
	return l
}

// agents are those that its workers can be.
func (l lane) agents() domain.Agents {
	return domain.Agents{l.agent, data.Codex{Sandboxes: l.agent.Sandboxes, SignIns: l.agent.SignIns}, data.OpenCode{Sandboxes: l.agent.Sandboxes}}
}

func (l lane) signIn() {
	l.Helper()
	at := filepath.Join(l.home, "sign-ins", "claude")
	if err := os.MkdirAll(at, 0o700); err != nil {
		l.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(at, "signed-in"), nil, 0o600); err != nil {
		l.Fatal(err)
	}
}

const allChecked = `!report {"summary": "It is built.", "checked": ["All tests pass"], "left": []}`

// start asks for a worker that does what the lines of task say.
func (l lane) start(item string, task ...string) string {
	l.Helper()
	started, err := usecases.NewStartWorkerUseCase(l.kept, l.shift, l.agents(), nil).Execute(usecases.StartWorkerInput{Project: l.project, Item: item, Title: "Add a crane", Task: strings.Join(task, "\n")})
	if err != nil || started.Refusal != "" {
		l.Fatal(started.Refusal, err)
	}
	return started.Worker.ID
}

func (l lane) run(id string) (domain.Worker, *domain.WorkerEnded) {
	l.Helper()
	ended, err := usecases.NewRunWorkerUseCase(l.kept, l.shift, l.calls, l.code, l.rooms, desk(l.project), l.agents()).Execute(usecases.RunWorkerInput{Project: l.project, ID: id})
	if err != nil {
		l.Fatal(err)
	}
	return l.worker(id), ended
}

func (l lane) worker(id string) domain.Worker {
	l.Helper()
	worker, err := l.kept.Update(l.project, id, func(*domain.Worker) bool { return false })
	if err != nil {
		l.Fatal(err)
	}
	return worker
}

func (l lane) bringIn(id string) usecases.BroughtInWork {
	l.Helper()
	brought, err := usecases.NewBringInWorkUseCase(l.kept, l.shift, l.code, &data.Servers{}).Execute(l.Context(), usecases.BringInWorkInput{Project: l.project, ID: id})
	if err != nil {
		l.Fatal(err)
	}
	return brought
}

func (l lane) says(path, text string) {
	l.Helper()
	if got, err := os.ReadFile(filepath.Join(l.project.Code, path)); err != nil || string(got) != text {
		l.Errorf("%s says %q, %v", path, got, err)
	}
}

func TestAWorkerBuildsAnItem(t *testing.T) {
	l := newLane(t)
	before := l.git(l.project.Code, "rev-parse", "next")
	id := l.start("012-crane", "!say I look around first.", "!run echo four >>main.txt; mkdir -p tests built; echo ok >tests/crane.txt; echo big >built/out", allChecked)
	worker, ended := l.run(id)
	if worker.State != domain.Finished || worker.Made == "" || ended != nil {
		t.Fatalf("it ended as %+v, %v", worker, ended)
	}
	want := []domain.Change{{Path: "main.txt", Kind: domain.Changed, Added: 1}, {Path: "tests/crane.txt", Kind: domain.Added, Added: 1}}
	if !slices.Equal(worker.Changes, want) {
		t.Errorf("it changed %+v", worker.Changes)
	}
	said := ""
	for _, step := range worker.Steps {
		said += step.Text + "\n"
	}
	for _, step := range []string{"Starting its sandbox", "I look around first.", "Ran echo four"} {
		if !strings.Contains(said, step) {
			t.Errorf("the steps do not say %q:\n%s", step, said)
		}
	}
	if difference, err := l.code.Difference(t.Context(), l.project, worker, "main.txt"); err != nil || !strings.Contains(difference, "\n+four") {
		t.Errorf("the difference is %q, %v", difference, err)
	}
	if now := l.git(l.project.Code, "rev-parse", "next"); now != before || l.git(l.project.Code, "status", "--porcelain") != "" {
		t.Error("the project changed before the work was brought in")
	}
	kept, err := l.rooms.Kept(t.Context())
	if err != nil || len(kept) != 1 || kept[l.project.Sandbox(1)] {
		t.Errorf("the sandboxes are %v, %v: its own should be kept, and not run", kept, err)
	}

	brought := l.bringIn(id)
	if brought.Merged.Brought.Branch != "next" || brought.Done == nil || brought.Done.Item != "012-crane" {
		t.Fatalf("bringing it in: %+v", brought)
	}
	l.says("main.txt", "one\ntwo\nthree\nfour\n")
	if log := l.git(l.project.Code, "log", "--format=%an: %s", before+"..next"); log != "Sam: Add a crane" {
		t.Errorf("the history got %q", log)
	}
	if l.git(l.project.Code, "status", "--porcelain") != "" {
		t.Error("the project's folder is not what its history says")
	}
	if l.git(l.server, "rev-parse", "next") != before {
		t.Error("it was sent to the code server")
	}
	if again := l.bringIn(id); again.Merged.Refusal == "" {
		t.Error("it came in twice")
	}

	// The next worker has what was brought in, and what the first one fetched, but nothing else of it.
	next, _ := l.run(l.start("013-rope", "!run grep -q four main.txt && test -f built/out && ! test -f ../report.json", allChecked))
	if next.State != domain.Finished || next.Made != "" {
		t.Errorf("the next one: %+v", next)
	}
	if kept, _ := l.rooms.Kept(t.Context()); len(kept) != 1 {
		t.Errorf("the next one got a sandbox of its own: %v", kept)
	}
}

func TestWorkStartsFromTheStagingBranchOfTheCodeServer(t *testing.T) {
	l := newLane(t)
	l.git(l.project.Code, "checkout", "-qb", "old")
	other := filepath.Join(l.home, "other")
	l.git(l.home, "clone", "-q", "-b", "next", l.server, other)
	if err := os.WriteFile(filepath.Join(other, "newer.txt"), []byte("newer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l.git(other, "add", "-A")
	l.git(other, "commit", "-qm", "Newer")
	l.git(other, "push", "-q")
	id := l.start("012-crane", "!run test -f newer.txt && echo crane >crane.txt", allChecked)
	if worker, _ := l.run(id); worker.State != domain.Finished || worker.From.Branch != "next" {
		t.Fatalf("it is %+v", worker)
	}
	// The branch is not the one that is checked out, so no file in the folder changes.
	if brought := l.bringIn(id); brought.Done == nil {
		t.Fatalf("bringing it in: %+v", brought)
	}
	if said := l.git(l.project.Code, "log", "--format=%s", "next"); said != "Add a crane\nNewer\nBy hand" {
		t.Errorf("next has %q", said)
	}
	if _, err := os.Stat(filepath.Join(l.project.Code, "crane.txt")); err == nil || l.git(l.project.Code, "branch", "--show-current") != "old" {
		t.Error("the folder has another branch now, or its files")
	}
}

func TestAClashChangesNothingAndNamesTheFiles(t *testing.T) {
	l := newLane(t)
	id := l.start("012-crane", "!run sed -i s/two/crane/ main.txt; echo fine >fine.txt", allChecked)
	l.run(id)
	l.commit(map[string]string{"main.txt": "one\nrope\nthree\n"})
	before := l.git(l.project.Code, "rev-parse", "next")
	brought := l.bringIn(id)
	if !slices.Equal(brought.Merged.Clash, []string{"main.txt"}) || brought.Done != nil || brought.Merged.Brought.Commit != "" {
		t.Errorf("bringing it in: %+v", brought)
	}
	if l.git(l.project.Code, "rev-parse", "next") != before || l.git(l.project.Code, "status", "--porcelain") != "" {
		t.Error("the project changed")
	}
	l.says("main.txt", "one\nrope\nthree\n")

	// Newer work beside it is no clash, and stays.
	other := l.start("013-rope", "!run echo rope >rope.txt", allChecked)
	l.run(other)
	l.commit(map[string]string{"beside.txt": "beside\n"})
	if brought := l.bringIn(other); brought.Done == nil {
		t.Errorf("work beside newer work: %+v", brought)
	}
	l.says("beside.txt", "beside\n")
	l.says("rope.txt", "rope\n")
}

func TestUnsavedChangesOfTheUserStay(t *testing.T) {
	l := newLane(t)
	id := l.start("012-crane", "!run echo four >>main.txt; echo new >new.txt", allChecked)
	l.run(id)
	l.write("main.txt", "mine\n")
	if brought := l.bringIn(id); !slices.Equal(brought.Merged.Unsaved, []string{"main.txt"}) || brought.Done != nil {
		t.Errorf("bringing it in: %+v", brought)
	}
	l.says("main.txt", "mine\n")
	if _, err := os.Stat(filepath.Join(l.project.Code, "new.txt")); err == nil {
		t.Error("a part of it came in")
	}
	l.write("main.txt", "one\ntwo\nthree\n")
	l.write("other.txt", "unsaved, and not in the way\n")
	if brought := l.bringIn(id); brought.Done == nil {
		t.Errorf("once nothing is in the way: %+v", brought)
	}
}

// A project can have Git take its hooks from any of its folders.
func TestWorkOnTheProjectsOwnHooksStartsPrograms(t *testing.T) {
	l := newLane(t)
	l.commit(map[string]string{"Tools/git-hooks/pre-commit": "#!/bin/sh\n"})
	l.git(l.project.Code, "config", "core.hooksPath", "Tools/git-hooks")
	worker, _ := l.run(l.start("012-crane", "!run echo true >>Tools/git-hooks/pre-commit; echo x >Tools/other", allChecked))
	starts := map[string]bool{}
	for _, change := range worker.Changes {
		starts[change.Path] = change.StartsPrograms()
	}
	if want := map[string]bool{"Tools/git-hooks/pre-commit": true, "Tools/other": false}; !maps.Equal(starts, want) {
		t.Errorf("it changed %+v", worker.Changes)
	}
}

// Nothing of a worker's may run outside its sandbox: not its Git's hooks and settings, and not
// the project's own hooks and filters, whose files it can change.
func TestNothingOfAWorkerRunsOutsideItsSandbox(t *testing.T) {
	l := newLane(t)
	ran := filepath.Join(l.home, "ran")
	script := "#!/bin/sh\necho \"$PWD: $0\" >>'" + ran + "'\ncat\n"
	// The project runs hooks and a filter that are files in it, as many do.
	l.commit(map[string]string{"hooks/post-merge": "#!/bin/sh\n", "tools/filter.sh": "#!/bin/sh\ncat\n", ".gitattributes": "*.dat filter=own\n", "a.dat": "a\n"})
	hooks := []string{"post-merge", "post-checkout", "pre-commit", "reference-transaction", "post-commit", "pre-merge-commit", "post-index-change", "fsmonitor"}
	l.git(l.project.Code, "config", "core.hooksPath", "hooks")
	l.git(l.project.Code, "config", "core.fsmonitor", "hooks/fsmonitor")
	l.git(l.project.Code, "config", "filter.own.smudge", "sh tools/filter.sh")
	l.git(l.project.Code, "config", "filter.own.clean", "sh tools/filter.sh")
	l.git(l.project.Code, "config", "filter.own.required", "true")
	hostile := filepath.Join(l.home, "hostile.sh")
	if err := os.WriteFile(hostile, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	inside := "!run "
	for _, hook := range hooks {
		inside += "cp '" + hostile + "' hooks/" + hook + "; cp '" + hostile + "' .git/hooks/" + hook + "; "
	}
	if runtime.GOOS != "windows" { // where the stand-in's sh makes a copy instead of a link
		inside += "ln -s '" + l.home + "' out; "
	}
	id := l.start("012-crane", inside+"cp '"+hostile+"' tools/filter.sh; echo b >>a.dat; echo b >b.dat; echo z >z.dat; printf '[merge \"own\"]\\n\\tdriver = sh tools/filter.sh\\n[core]\\n\\tfsmonitor = sh tools/filter.sh\\n' >>.git/config; "+
		"echo '* filter=own diff=own merge=own' >.gitattributes", allChecked)
	worker, _ := l.run(id)
	if worker.Made == "" {
		t.Fatalf("it made nothing: %+v", worker)
	}
	if _, err := l.code.Difference(t.Context(), l.project, worker, "a.dat"); err != nil {
		t.Error(err)
	}
	if _, err := usecases.NewCopyWorkUseCase(l.kept, l.code).Execute(t.Context(), usecases.CopyWorkInput{Project: l.project, ID: id}); err != nil {
		t.Fatal(err)
	}
	folder := l.worker(id).Copy
	if info, err := os.Lstat(filepath.Join(folder, "out")); runtime.GOOS != "windows" && (err != nil || !info.Mode().IsRegular()) {
		t.Errorf("a link that leads out of the copy: %v, %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(folder, ".git")); err == nil {
		t.Error("the copy has something of Git's")
	}
	if brought := l.bringIn(id); brought.Done == nil {
		t.Fatalf("bringing it in: %+v", brought)
	}
	l.says("a.dat", "a\nb\n")
	// Another worker starts from what came in.
	l.run(l.start("013-rope", allChecked))
	said, err := os.ReadFile(ran)
	if err != nil {
		t.Fatal("not even in the sandbox did it run, so this shows nothing:", err)
	}
	for line := range strings.Lines(string(said)) {
		// The stand-in's sandboxes are folders of this computer.
		if !strings.Contains(line, "/sandboxes/boxes/") {
			t.Errorf("this ran outside its sandbox: %s", line)
		}
	}
}

func TestAWorkerThatCannotGoOn(t *testing.T) {
	l := newLane(t)
	failed, ended := l.run(l.start("012-crane", "!fail You have reached your limit."))
	if failed.State != domain.Failed || !strings.Contains(failed.Trouble.Text, "reached your limit") || ended == nil {
		t.Errorf("one with nothing made: %+v, %v", failed, ended)
	}
	half, ended := l.run(l.start("012-crane", "!run echo half >half.txt", "!fail You have reached your limit."))
	if half.State != domain.Failed || half.Made == "" || !half.WaitsForCheck() || ended != nil {
		t.Errorf("one that made something: %+v, %v", half, ended)
	}
	if err := os.Remove(filepath.Join(l.home, "sign-ins", "claude", "signed-in")); err != nil {
		t.Fatal(err)
	}
	out, _ := l.run(l.start("012-crane", allChecked))
	if out.State != domain.Failed || out.Trouble.Help != domain.SignIn {
		t.Errorf("one that is not signed in: %+v", out)
	}
	if err := os.Remove(filepath.Join(l.home, "sandboxes", "in-use.json")); err != nil {
		t.Fatal(err)
	}
	none, _ := l.run(l.start("012-crane", allChecked))
	if none.State != domain.Failed || none.Trouble.Help != domain.SetUp {
		t.Errorf("one without sandboxes: %+v", none)
	}
}

func TestStoppingAWorkerKeepsWhatItMade(t *testing.T) {
	l := newLane(t)
	id := l.start("012-crane", "!run echo half >half.txt", "!say Now I wait.", "!wait")
	over := make(chan domain.Worker)
	go func() { worker, _ := l.run(id); over <- worker }()
	if !machine.Until(func() bool {
		steps := l.worker(id).Steps
		return len(steps) > 0 && steps[len(steps)-1].Text == "Now I wait."
	}) {
		t.Fatalf("it never waited: %+v", l.worker(id))
	}
	if again, err := usecases.NewStartWorkerUseCase(l.kept, l.shift, l.agents(), nil).Execute(usecases.StartWorkerInput{Project: l.project, Item: "012-crane"}); err != nil || again.Refusal == "" {
		t.Errorf("a second worker got the item: %+v, %v", again, err)
	}
	if other := l.start("013-rope"); l.project.Sandbox(2) != second(l, other) {
		t.Error("a second worker shares the sandbox of the first")
	}
	_, _ = usecases.NewStopWorkerUseCase(l.kept, l.shift).Execute(usecases.StopWorkerInput{Project: l.project, ID: id})
	if worker := <-over; worker.State != domain.Stopped || worker.Made == "" || !worker.WaitsForCheck() {
		t.Errorf("it is %+v", worker)
	}
}

// second ends the worker called id before it began, and returns the sandbox it had.
func second(l lane, id string) string {
	turn := l.shift.Work(l.project, id, "Claude")
	sandbox, end := turn.Sandbox, turn.End
	end()
	return sandbox
}

func TestClearingALaneKeepsWhatWasMade(t *testing.T) {
	l := newLane(t)
	id := l.start("012-crane", "!run echo crane >crane.txt", allChecked)
	l.run(id)
	if _, err := usecases.NewCopyWorkUseCase(l.kept, l.code).Execute(t.Context(), usecases.CopyWorkInput{Project: l.project, ID: id}); err != nil {
		t.Fatal(err)
	}
	folder := l.worker(id).Copy
	if err := usecases.NewClearLaneUseCase(l.kept, l.shift, l.calls, l.rooms, &data.Servers{}, data.Stages{}).Execute(t.Context(), l.project); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); err == nil || l.worker(id).Copy != "" {
		t.Error("the copy is still there")
	}
	if kept, err := l.rooms.Kept(t.Context()); err != nil || len(kept) != 0 {
		t.Errorf("there are still %v, %v", kept, err)
	}
	if brought := l.bringIn(id); brought.Done == nil {
		t.Errorf("bringing it in afterwards: %+v", brought)
	}
	// A project whose folder is gone leaves no sandbox either.
	l.run(l.start("013-rope", allChecked))
	if err := os.RemoveAll(l.project.Code); err != nil {
		t.Fatal(err)
	}
	if err := usecases.NewTidyLanesUseCase(l.kept, l.shift, l.calls, l.code, l.rooms, data.Booths{Rooms: l.rooms}).Execute(t.Context(), filepath.Dir(l.project.Code)); err != nil {
		t.Fatal(err)
	}
	if kept, _ := l.rooms.Kept(t.Context()); len(kept) != 0 {
		t.Errorf("the project is gone, and left %v", kept)
	}
}

// A file that Git ignores is in no history, so bringing in must not write over it.
func TestAnIgnoredFileOfTheUserStays(t *testing.T) {
	l := newLane(t)
	id := l.start("012-crane", "!run mkdir -p built; echo theirs >built/out; git add -f built/out", allChecked)
	l.run(id)
	l.write("built/out", "mine\n")
	if brought := l.bringIn(id); !slices.Equal(brought.Merged.Unsaved, []string{"built/out"}) || brought.Done != nil {
		t.Errorf("bringing it in: %+v", brought)
	}
	l.says("built/out", "mine\n")
}

// Commits that the user has not sent yet are no part of what a worker starts from, and stay
// below what it brings in.
func TestCommitsNotSentAreNotWhereAWorkerStarts(t *testing.T) {
	l := newLane(t)
	sent := l.git(l.project.Code, "rev-parse", "next")
	l.write("mine.txt", "mine\n")
	l.git(l.project.Code, "add", "-A")
	l.git(l.project.Code, "commit", "-qm", "Not sent")
	id := l.start("012-crane", "!run ! test -f mine.txt && echo crane >crane.txt", allChecked)
	if worker, _ := l.run(id); worker.State != domain.Finished || worker.From.Commit != sent {
		t.Fatalf("it is %+v", worker)
	}
	if brought := l.bringIn(id); brought.Done == nil {
		t.Fatalf("bringing it in: %+v", brought)
	}
	l.says("mine.txt", "mine\n")
	l.says("crane.txt", "crane\n")
	// Once qbs's own work waits to be sent, the next one starts from it.
	now := l.git(l.project.Code, "rev-parse", "next")
	if next, _ := l.run(l.start("013-rope", "!run test -f crane.txt", allChecked)); next.From.Commit != now {
		t.Errorf("the next one started from %s, not %s", next.From.Commit, now)
	}
}

// Git takes a file that is no bundle for a pointer to a repository.
func TestOnlyABundleIsTaken(t *testing.T) {
	l := newLane(t)
	id := l.start("012-crane")
	if err := os.MkdirAll(filepath.Join(l.kept.Dir), 0o700); err != nil {
		t.Fatal(err)
	}
	base := l.git(l.project.Code, "rev-parse", "next")
	if err := l.code.Pack(t.Context(), l.project, base, io.Discard); err != nil {
		t.Fatal(err)
	}
	_, _, err := l.code.Keep(t.Context(), l.project, id, base, strings.NewReader("gitdir: "+filepath.Join(l.project.Code, ".git")+"\n"))
	if err == nil || !strings.Contains(err.Error(), "not a Git bundle") {
		t.Errorf("it took it: %v", err)
	}
}

// A worker can send what its Git would never make, such as a file that leads out of the project.
// It is refused when it is kept, whatever Git the user has.
func TestBadEntriesAreRefused(t *testing.T) {
	l := newLane(t)
	base := l.git(l.project.Code, "rev-parse", "next")
	if err := l.code.Pack(t.Context(), l.project, base, io.Discard); err != nil {
		t.Fatal(err)
	}
	worker := filepath.Join(l.home, "worker")
	l.git(l.home, "clone", "-q", l.server, worker)
	blob := l.git(worker, "rev-parse", base+":main.txt")
	bad := filepath.Join(l.home, "modules")
	if err := os.WriteFile(bad, []byte("[submodule \"a\"]\n\tpath = a\n\turl = -u./run\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	modules := l.git(worker, "hash-object", "-w", bad)
	inside := map[string]string{} // what each tree holds
	// tree writes one with entries, each a mode and a name, all of what id names.
	tree := func(id string, entries ...string) string {
		raw, err := hex.DecodeString(id)
		if err != nil {
			t.Fatal(err)
		}
		var body bytes.Buffer
		for _, entry := range entries {
			body.WriteString(entry + "\x00")
			body.Write(raw)
		}
		// Git would not make most of them itself.
		cmd := exec.Command("git", "-C", worker, "hash-object", "-t", "tree", "-w", "--literally", "--stdin")
		cmd.Stdin = &body
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		written := strings.TrimSpace(string(out))
		inside[written] = id
		return written
	}
	folder := tree(blob, "100644 x")
	keep := func(sent string) (string, []domain.Change, error) {
		commit := l.git(worker, "-c", "user.name=worker", "-c", "user.email=worker@localhost", "commit-tree", sent, "-p", base, "-m", "work")
		objects := commit + "\n"
		for id := sent; id != ""; id = inside[id] {
			objects += id + "\n"
		}
		// Written by hand, since Git itself refuses to put some of them in a bundle.
		pack := exec.Command("git", "-C", worker, "pack-objects", "--quiet", "--stdout")
		pack.Stdin = strings.NewReader(objects)
		packed, err := pack.Output()
		if err != nil {
			t.Fatal(err)
		}
		return l.code.Keep(t.Context(), l.project, "1", base, io.MultiReader(strings.NewReader("# v2 git bundle\n-"+base+"\n"+commit+" refs/qbs/made\n\n"), bytes.NewReader(packed)))
	}
	for name, sent := range map[string]string{
		"a file in .git":                tree(folder, "40000 .git"),
		"one in .GIT":                   tree(folder, "40000 .GIT"),
		"one in .git for Windows":       tree(folder, "40000 git~1"),
		"one in .git for a Mac":         tree(folder, "40000 .g\u200cit"),
		"a file above the project":      tree(folder, "40000 .."),
		"a file in .":                   tree(folder, "40000 ."),
		"a bad one further in":          tree(tree(folder, "40000 .git"), "40000 deep"),
		"a path as a name":              tree(blob, "100644 ../x"),
		"a whole path as a name":        tree(blob, "100644 /x"),
		"no name":                       tree(blob, "100644 "),
		"one name twice":                tree(blob, "100644 x", "100644 x"),
		"a link and a folder, one name": tree(folder, "120000 x", "40000 x"),
		"names in no order":             tree(blob, "100644 b", "100644 a"),
		"a link as .gitmodules":         tree(blob, "120000 .gitmodules"),
		"a submodule that is a command": tree(modules, "100644 .gitmodules"),
	} {
		if made, _, err := keep(sent); err == nil || made != "" || !strings.Contains(err.Error(), "does not take what the worker made") {
			t.Errorf("%s: it was kept as %q, %v", name, made, err)
		}
		made := filepath.Join(l.kept.Dir, "*", "made.git")
		found, _ := filepath.Glob(made)
		if refs := l.git(found[0], "for-each-ref", "refs/qbs/came", "refs/qbs/made"); refs != "" {
			t.Errorf("%s: something of it is held as %s", name, refs)
		}
	}
	// What is not bad comes in, a link and a file that starts a program included.
	if made, changes, err := keep(tree(blob, "100755 run.sh", "120000 to")); err != nil || made == "" || len(changes) != 4 {
		t.Errorf("good work: %q, %+v, %v", made, changes, err)
	}
	if left, _ := filepath.Glob(filepath.Join(l.kept.Dir, "*", "*-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

// Since Git 2.54 hooks can stand in its settings too, and one may run a file of the project.
func TestNoHookOfTheSettingsRuns(t *testing.T) {
	l := newLane(t)
	ran := filepath.Join(l.home, "ran")
	l.commit(map[string]string{"tools/hook.sh": "#!/bin/sh\n"})
	for _, event := range []string{"post-merge", "reference-transaction", "post-checkout", "post-index-change"} {
		l.git(l.project.Code, "config", "hook.Own "+event+".command", "sh tools/hook.sh")
		l.git(l.project.Code, "config", "hook.Own "+event+".event", event)
	}
	id := l.start("012-crane", "!run echo 'echo ran >>\""+filepath.ToSlash(ran)+"\"' >tools/hook.sh; echo b >b.txt", allChecked)
	l.run(id)
	if brought := l.bringIn(id); brought.Done == nil {
		t.Fatalf("bringing it in: %+v", brought)
	}
	// The hook is now what the worker wrote, and the next one starts from there.
	id = l.start("013-rope", "!run echo c >c.txt", allChecked)
	l.run(id)
	if brought := l.bringIn(id); brought.Done == nil {
		t.Fatalf("bringing in the second: %+v", brought)
	}
	if said, err := os.ReadFile(ran); err == nil {
		t.Errorf("a hook of the settings ran: %s", said)
	}
	if major, minor := gitVersion(t); major > 2 || major == 2 && minor >= 54 {
		if l.git(l.project.Code, "checkout", "-q", "-b", "other"); !exists(ran) {
			t.Error("Git runs no hook of the settings at all, so this shows nothing")
		}
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func gitVersion(t *testing.T) (major, minor int) {
	t.Helper()
	out, err := exec.Command("git", "version").Output()
	if _, scanned := fmt.Sscanf(string(out), "git version %d.%d", &major, &minor); err != nil || scanned != nil {
		t.Fatal(string(out), err, scanned)
	}
	return major, minor
}

// One that only asks, and writes nothing else in its report, waits too. Its sandbox is closed
// meanwhile, and it carries on with what it had made.
func TestAWorkerThatAsksGivesItsPlaceBackAndCarriesOn(t *testing.T) {
	l := newLane(t)
	l.calls.Run = func(context.Context, domain.Project, <-chan struct{}) error { return nil } // the chat that hears of it
	id := l.start("012-crane", "!run echo half >half.txt", `!report {"question": "Which colour?"}`)
	worker, ended := l.run(id)
	if worker.State != domain.Asking || worker.Report.Question != "Which colour?" || len(worker.Report.Left) == 0 || worker.Made == "" || ended != nil {
		t.Fatalf("it is %+v, %v", worker, ended)
	}
	if kept, err := l.rooms.Kept(t.Context()); err != nil || kept[l.project.Sandbox(1)] || l.shift.On(l.project, id) {
		t.Errorf("it still has its place: %v, %v", kept, err)
	}
	told, err := usecases.NewTellWorkerUseCase(l.kept, l.shift, nil).Execute(usecases.TellWorkerInput{Project: l.project, ID: id, Message: "Blue.\n!run test -f half.txt && echo blue >colour.txt\n" + allChecked})
	if err != nil || !told.Again {
		t.Fatalf("%+v, %v", told, err)
	}
	if worker, _ = l.run(id); worker.State != domain.Finished || worker.Report.Question != "" || len(worker.Changes) != 2 {
		t.Errorf("after the answer it is %+v", worker)
	}
}
