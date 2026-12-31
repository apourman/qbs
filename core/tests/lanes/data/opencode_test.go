package data_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

const hy4 = "hy4-flash-free"

func (l lane) allow(free bool) {
	l.Helper()
	if err := usecases.NewAllowFreeModelsUseCase(l.kept, l.shift, l.agents()).Execute(usecases.AllowFreeModelsInput{Project: l.project, Allow: free}); err != nil {
		l.Fatal(err)
	}
}

// withFree is a lane in which free models may work, and nobody signed in to them.
func withFree(t *testing.T) lane {
	t.Helper()
	l := newLane(t)
	l.calls.Run = func(context.Context, domain.Project, <-chan struct{}) error { return nil } // the chat that hears of it
	l.allow(true)
	return l
}

func (l lane) startFree(item string, task ...string) usecases.StartWorkerResult {
	l.Helper()
	started, err := usecases.NewStartWorkerUseCase(l.kept, l.shift, l.agents(), nil).Execute(usecases.StartWorkerInput{Project: l.project, Item: item, Title: "Add a crane", Task: strings.Join(task, "\n"), Model: hy4})
	if err != nil {
		l.Fatal(err)
	}
	return started
}

func TestAFreeModelBuildsAnItemWithoutASignIn(t *testing.T) {
	l := withFree(t)
	id := l.startFree("012-crane", "!run echo four >>main.txt", "!say It has four lines.", allChecked).Worker.ID
	worker, _ := l.run(id)
	if worker.State != domain.Finished || worker.Agent != "OpenCode" || len(worker.Changes) != 1 || worker.Report.Summary != "It is built." {
		t.Fatalf("it ended as %+v", worker)
	}
	for _, step := range []string{"OpenCode is at work\n", "Ran echo four >>main.txt\n", "It has four lines.\n"} {
		if !strings.Contains(allSteps(worker), step) {
			t.Errorf("its steps lack %q:\n%s", step, allSteps(worker))
		}
	}
	if used := (domain.Tokens{In: 2 * 1200, Out: 2 * 500, CacheRead: 2 * 8000, CacheWritten: 2 * 300}); worker.Tokens[hy4] != used {
		t.Errorf("it says it used %+v", worker.Tokens)
	}

	// Its database went with the sandbox's home, and the conversation did not.
	l.carryOn(id, "!recall\n"+allChecked)
	if worker, _ = l.run(id); worker.State != domain.Finished || !strings.Contains(allSteps(worker), "I was told 2 things.") {
		t.Fatalf("it did not carry on: %+v", worker)
	}
	// Nor is it gone when qbs was killed before it could save it: the sandbox has it.
	if err := l.rooms.Forget(l.project); err != nil {
		t.Fatal(err)
	}
	l.carryOn(id, "!recall\n"+allChecked)
	if worker, _ = l.run(id); worker.State != domain.Finished || !strings.Contains(allSteps(worker), "I was told 3 things.") {
		t.Fatalf("it did not carry on from its sandbox: %+v", worker)
	}
	if err := errors.Join(l.rooms.Remove(t.Context(), l.project.SandboxOf("OpenCode", 1)), l.rooms.Forget(l.project)); err != nil {
		t.Fatal(err)
	}
	l.carryOn(id, "!recall")
	if worker, _ = l.run(id); worker.State != domain.Failed || worker.Trouble != domain.ErrForgotten {
		t.Errorf("without its conversation it ended as %+v", worker)
	}
}

func TestAFreeModelSaysWhyItStopped(t *testing.T) {
	for task, says := range map[string]string{
		"!fail The free models are busy.": "OpenCode stopped: The free models are busy.",
		"!die":                            "OpenCode stopped: it broke",
	} {
		l := withFree(t)
		worker, _ := l.run(l.startFree("012-crane", "!run echo four >>main.txt", task).Worker.ID)
		if worker.State != domain.Failed || worker.Trouble.Text != says || worker.Made == "" {
			t.Errorf("%s: it ended as %+v", task, worker)
		}
	}
}

func TestNothingGoesToAFreeModelBeforeTheUserAllowsIt(t *testing.T) {
	l := newLane(t)
	l.calls.Run = func(context.Context, domain.Project, <-chan struct{}) error { return nil }
	if started := l.startFree("012-crane", allChecked); !strings.Contains(started.Refusal, "Free models are off for this project") || started.Worker.ID != "" {
		t.Fatalf("it began: %+v", started)
	}
	other := domain.Project{Name: "lighthouse", Code: filepath.Join(l.home, "repos", "lighthouse")}
	l.allow(true)
	if allowed, err := l.kept.FreeModels(other); allowed || err != nil {
		t.Errorf("another project allows them too: %v, %v", allowed, err)
	}

	// One that is at work ends at once when the user changes their mind, and its work stays here.
	id := l.startFree("012-crane", "!run echo four >>main.txt", "!say Now I wait.", "!wait").Worker.ID
	over := make(chan domain.Worker, 1)
	go func() { worker, _ := l.run(id); over <- worker }()
	if !machine.Until(func() bool { return strings.Contains(allSteps(l.worker(id)), "Now I wait.") }) {
		t.Fatalf("it never waited: %+v", l.worker(id))
	}
	l.allow(false)
	if worker := <-over; worker.State != domain.Stopped || worker.Made == "" {
		t.Errorf("it ended as %+v", worker)
	}
	// Nor does it go on, whoever says so.
	l.carryOn(id, "!run echo five >>main.txt")
	if worker, _ := l.run(id); worker.State != domain.Failed || !strings.Contains(worker.Trouble.Text, "Free models are off for this project") || strings.Contains(allSteps(worker), "echo five >>main.txt\nSaving") {
		t.Errorf("it went on: %+v", worker)
	}
	// Once they are allowed again, it has not forgotten what it was at when it was ended.
	l.allow(true)
	l.carryOn(id, "!recall\n"+allChecked)
	if worker, _ := l.run(id); worker.State != domain.Finished || !strings.Contains(allSteps(worker), "I was told 2 things.") {
		t.Errorf("it did not carry on: %+v", worker)
	}
	l.allow(false)
	// What a worker learned about the project is another file, so it brings nothing back.
	if err := usecases.NewTryProjectAgainUseCase(l.kept).Execute(l.project); err != nil {
		t.Fatal(err)
	}
	if allowed, err := l.kept.FreeModels(l.project); allowed || err != nil {
		t.Errorf("they are allowed again: %v, %v", allowed, err)
	}
}

func TestAYesToFreeModelsIsForThatProjectAlone(t *testing.T) {
	l := withFree(t)
	is := func(want bool, when string) {
		t.Helper()
		if allowed, err := l.kept.FreeModels(l.project); allowed != want || err != nil {
			t.Errorf("%s they are allowed: %v, %v", when, allowed, err)
		}
	}
	is(true, "after the yes")
	// Another project takes its place, also one with a yes that somebody else put there.
	if err := os.Rename(l.project.Code, l.project.Code+"-before"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(l.project.Code, 0o755); err != nil {
		t.Fatal(err)
	}
	is(false, "in an empty folder at its place")
	if err := usecases.NewAllowFreeModelsUseCase(l.kept, l.shift, l.agents()).Execute(usecases.AllowFreeModelsInput{Project: l.project, Allow: true}); err == nil {
		t.Error("a project without a repository can allow them")
	}
	l.git(l.project.Code, "init", "-q")
	is(false, "in another project at its place")
	if err := os.WriteFile(filepath.Join(l.project.Code, ".git", "qbs-free-models"), []byte("yes"), 0o600); err != nil {
		t.Fatal(err)
	}
	is(false, "in one with a yes of its own")
	l.allow(true)
	is(true, "after a yes for that one")

	// A link that somebody put there leads nowhere, neither for reading nor for writing.
	there, other := filepath.Join(l.project.Code, ".git", "qbs-free-models"), filepath.Join(t.TempDir(), "other")
	if err := os.Rename(there, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, there); err != nil {
		t.Skip("this computer makes no links: ", err)
	}
	is(false, "through a link")
	before, _ := os.ReadFile(other)
	l.allow(true)
	is(true, "after a yes in place of the link")
	if after, err := os.ReadFile(other); err != nil || string(after) != string(before) {
		t.Errorf("the yes was written through the link: %q, %v", after, err)
	}
}

func TestAFreeModelGetsNoSignInAndTheUsersInstructions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for a sandbox makes copies and no links here")
	}
	l := withFree(t)
	at := filepath.Join(l.home, ".config", "opencode", "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("Write plainly."), 0o600); err != nil {
		t.Fatal(err)
	}
	worker, _ := l.run(l.startFree("012-crane", `!run { cat "$HOME/.config/opencode/AGENTS.md"; ls "$HOME/.agents/skills"; } >seen.txt`, allChecked).Worker.ID)
	if worker.State != domain.Finished {
		t.Fatalf("it ended as %+v", worker)
	}
	l.bringIn(worker.ID)
	seen := l.git(l.project.Code, "show", "next:seen.txt")
	for _, part := range []string{"Write plainly.", "# In a worker's sandbox", "count"} {
		if !strings.Contains(seen, part) {
			t.Errorf("it lacks %q in:\n%s", part, seen)
		}
	}
	made, err := l.rooms.Sandboxes.List(t.Context())
	if err != nil || len(made) != 1 {
		t.Fatalf("there are %+v, %v", made, err)
	}
	for _, folder := range made[0].Folders {
		for _, agent := range []string{"claude", "codex"} {
			if strings.HasPrefix(folder.Here, filepath.Join(l.home, "sign-ins", agent)) {
				t.Errorf("it has %s", folder.Here)
			}
		}
	}
}
