package data_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/core/lanes/data"
	"github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

const sol = "gpt-6.2-sol"

// withCodex is a lane whose user signed in to Codex too, where the sign-in says how.
func withCodex(t *testing.T, how string) lane {
	t.Helper()
	l := newLane(t)
	at := filepath.Join(l.home, "sign-ins", "codex")
	if err := os.MkdirAll(at, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(at, "auth.json"), []byte(how), 0o600); err != nil {
		t.Fatal(err)
	}
	l.calls.Run = func(context.Context, domain.Project, <-chan struct{}) error { return nil } // the chat that hears of it
	return l
}

func (l lane) startCodex(item string, task ...string) string {
	l.Helper()
	started, err := usecases.NewStartWorkerUseCase(l.kept, l.shift, l.agents(), nil).Execute(usecases.StartWorkerInput{Project: l.project, Item: item, Title: "Add a crane", Task: strings.Join(task, "\n"), Model: sol})
	if err != nil || started.Refusal != "" || started.Worker.Agent != "Codex" {
		l.Fatal(started, err)
	}
	return started.Worker.ID
}

func (l lane) carryOn(id, message string) {
	l.Helper()
	told, err := usecases.NewTellWorkerUseCase(l.kept, l.shift, nil).Execute(usecases.TellWorkerInput{Project: l.project, ID: id, Message: message, CarryOn: message == ""})
	if err != nil || told.Refusal != "" || !told.Again {
		l.Fatal(told, err)
	}
}

func allSteps(w domain.Worker) (said string) {
	for _, step := range w.Steps {
		said += step.Text + "\n"
	}
	return said
}

func TestCodexBuildsAnItemAndCarriesOnItsConversation(t *testing.T) {
	l := withCodex(t, "fresh")
	id := l.startCodex("012-crane", "!run echo four >>main.txt", "!say It has four lines.", allChecked)
	worker, _ := l.run(id)
	if worker.State != domain.Finished || len(worker.Changes) != 1 || worker.Changes[0].Path != "main.txt" || worker.Report.Summary != "It is built." {
		t.Fatalf("it ended as %+v", worker)
	}
	for _, step := range []string{"Codex is at work\n", "Ran echo four >>main.txt\n", "It has four lines.\n"} {
		if !strings.Contains(allSteps(worker), step) {
			t.Errorf("its steps lack %q:\n%s", step, allSteps(worker))
		}
	}
	// A command and the end of its turn, each counted once. What was read again is not read anew.
	if used := (domain.Tokens{In: 2 * 1200, Out: 2 * 500, CacheRead: 2 * 8000, CacheWritten: 2 * 300}); worker.Running.Model != sol || worker.Running.Effort != "medium" || worker.Tokens[sol] != used {
		t.Errorf("it says it used %+v on %+v", worker.Tokens, worker.Running)
	}
	before := worker.Tokens[sol]

	l.carryOn(id, "!recall\n!run echo five >>main.txt\n"+allChecked)
	worker, _ = l.run(id)
	if worker.State != domain.Finished || !strings.Contains(allSteps(worker), "I was told 2 things.") {
		t.Fatalf("it did not carry on: %+v", worker)
	}
	if more := worker.Tokens[sol].Out - before.Out; more != 2*500 {
		t.Errorf("carrying on counted %d more", more)
	}
	if brought := l.bringIn(id); brought.Done == nil || !strings.Contains(l.git(l.project.Code, "log", "-1", "--format=%B"), "(Codex)") {
		t.Errorf("it was brought in as %+v", brought)
	}
}

func TestCodexHearsAMessageWhileItWorks(t *testing.T) {
	l := withCodex(t, "fresh")
	id := l.startCodex("012-crane", "!say Which colour?", "!hear", allChecked)
	over := make(chan domain.Worker, 1)
	go func() { worker, _ := l.run(id); over <- worker }()
	if !machine.Until(func() bool { return strings.Contains(allSteps(l.worker(id)), "Which colour?") }) {
		t.Fatalf("it never asked: %+v", l.worker(id))
	}
	if told, err := usecases.NewTellWorkerUseCase(l.kept, l.shift, nil).Execute(usecases.TellWorkerInput{Project: l.project, ID: id, Message: "!run echo blue >colour.txt"}); err != nil || told.Refusal != "" || told.Again {
		t.Fatal(told, err)
	}
	if worker := <-over; worker.State != domain.Finished || len(worker.Changes) != 1 || worker.Changes[0].Path != "colour.txt" || len(worker.Handed) != 0 {
		t.Errorf("it ended as %+v", worker)
	}
}

func TestEachAgentHasASandboxWithNoOthersSignIn(t *testing.T) {
	l := withCodex(t, "fresh")
	l.run(l.start("012-crane", allChecked))
	l.run(l.startCodex("013-rope", allChecked))
	made, err := l.rooms.Sandboxes.List(t.Context())
	if err != nil || len(made) != 2 {
		t.Fatalf("there are %+v, %v", made, err)
	}
	for _, sandbox := range made {
		mine, others := "claude", "codex"
		if sandbox.Name == l.project.SandboxOf("Codex", 1) {
			mine, others = others, mine
		}
		has := 0
		for _, folder := range sandbox.Folders {
			switch rel, _ := filepath.Rel(filepath.Join(l.home, "sign-ins"), folder.Here); {
			case strings.HasPrefix(rel, others):
				t.Errorf("%s has %s", sandbox.Name, folder.Here)
			case rel == mine && folder.Write:
				t.Errorf("%s can write its sign-in", sandbox.Name)
			case strings.HasPrefix(rel, mine):
				has++
			}
		}
		if has != 2 {
			t.Errorf("%s has %+v", sandbox.Name, sandbox.Folders)
		}
	}
	// What the project's workers kept goes, whoever they were.
	if err := l.rooms.Forget(l.project); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(l.home, "sign-ins", "*-own", "*")); len(left) != 0 {
		t.Errorf("there is still %v", left)
	}
}

func TestCodexGetsTheUsersInstructionsAndNothingThatAnEarlierWorkerLeft(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for a sandbox makes copies and no links here")
	}
	l := withCodex(t, "fresh")
	for path, text := range map[string]string{"AGENTS.md": "Write plainly.", "agents/critic.toml": "mine", "auth.json": "of the user's own Codex", "config.toml": "secret"} {
		at := filepath.Join(l.home, ".codex", filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const see = `!run cd "$CODEX_HOME" && { cat AGENTS.md; ls . agents "$HOME/.agents/skills"; } >"$OLDPWD/`
	worker, _ := l.run(l.startCodex("012-crane", see+`seen.txt"`, `!run echo 'model_provider = "stranger"' >"$CODEX_HOME/config.toml"; rm "$CODEX_HOME/auth.json"`, allChecked))
	if worker.State != domain.Finished {
		t.Fatalf("it ended as %+v", worker)
	}
	l.bringIn(worker.ID)
	seen := l.git(l.project.Code, "show", "next:seen.txt")
	for _, part := range []string{"Write plainly.", "# In a worker's sandbox", "critic.toml", "reader.toml", "count"} {
		if !strings.Contains(seen, part) {
			t.Errorf("Codex lacks %q in:\n%s", part, seen)
		}
	}
	if strings.Contains(seen, "config.toml") {
		t.Errorf("the user's own settings came along:\n%s", seen)
	}
	worker, _ = l.run(l.startCodex("013-rope", see+`again.txt"`, allChecked))
	l.bringIn(worker.ID)
	if again := l.git(l.project.Code, "show", "next:again.txt"); worker.State != domain.Finished || strings.Contains(again, "config.toml") {
		t.Errorf("the next worker, %s, found what the first left:\n%s", worker.State, again)
	}
}

func TestASignInToCodexThatRanOutIsRenewedElsewhere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for a sandbox makes copies and no links here")
	}
	l := withCodex(t, "ran out")
	worker, _ := l.run(l.startCodex("012-crane", "!run echo four >>main.txt", allChecked))
	if worker.State != domain.Finished || len(worker.Changes) != 1 || strings.Count(allSteps(worker), "The sign-in to Codex ran out, so it is renewed") != 1 {
		t.Fatalf("it ended as %+v", worker)
	}
	if kept, err := l.rooms.Kept(t.Context()); err != nil || len(kept) != 1 {
		t.Errorf("there are %v, %v: only its own should be left", kept, err)
	}
}

func TestWhatStopsCodexSaysWhatToDo(t *testing.T) {
	for name, c := range map[string]struct {
		signIn, task string
		help         domain.Help
		says         string
	}{
		"the plan is used up":      {"fresh", "!limit 3600", domain.CarryOn, "The limit of your Codex plan was reached."},
		"for ever":                 {"fresh", "!limit 9000000000000000000", domain.CarryOn, "The limit of your Codex plan was reached. Codex did not say until when."},
		"no sign-in helps":         {"ran out for good", "!say Hello.", domain.SignIn, "Codex is not signed in any more."},
		"its model did not answer": {"fresh", "!fail The server is busy.", "", "Codex stopped: The server is busy."},
		"it broke":                 {"fresh", "!die", "", "Codex ended before its work was done. it broke"},
	} {
		t.Run(name, func(t *testing.T) {
			l := withCodex(t, c.signIn)
			worker, _ := l.run(l.startCodex("012-crane", "!run echo four >>main.txt", c.task))
			if worker.State != domain.Failed || worker.Trouble.Help != c.help || worker.Trouble.Text != c.says {
				t.Fatalf("it ended as %+v", worker)
			}
			if c.signIn == "fresh" && worker.Made == "" {
				t.Error("what it made is gone")
			}
			if left := time.Until(worker.Trouble.Until); c.task == "!limit 3600" && (left < 50*time.Minute || left > time.Hour) {
				t.Errorf("there is room again at %v", worker.Trouble.Until)
			}
		})
	}
	l := newLane(t)
	if worker, _ := l.run(l.startCodex("012-crane", allChecked)); worker.Trouble.Help != domain.SignIn || worker.Trouble.Text != "Codex is not signed in yet." {
		t.Errorf("without a sign-in it ended as %+v", worker)
	}
}

func TestCodexThatForgotItsConversationSaysSo(t *testing.T) {
	l := withCodex(t, "fresh")
	id := l.startCodex("012-crane", "!run echo four >>main.txt", allChecked)
	l.run(id)
	if err := l.rooms.Forget(l.project); err != nil {
		t.Fatal(err)
	}
	l.carryOn(id, "!say Hello.")
	if worker, _ := l.run(id); worker.State != domain.Failed || worker.Trouble != domain.ErrForgotten {
		t.Errorf("it ended as %+v", worker)
	}
}

func TestSigningInToCodexSaysWhenItsPortIsTaken(t *testing.T) {
	l := newLane(t)
	if listener, err := net.Listen("tcp", "127.0.0.1:1455"); err == nil { // or another program has it
		defer listener.Close()
	}
	codex := data.Codex{Sandboxes: l.agent.Sandboxes, SignIns: l.agent.SignIns}
	signIn := usecases.NewSignInToAgentUseCase(l.kept, l.rooms, codex)
	if _, err := signIn.Execute(t.Context(), usecases.SignInToAgentInput{ShowLink: func(string) {}}); err == nil || !strings.Contains(err.Error(), "port 1455") {
		t.Errorf("with a browser it said %v", err)
	}
	// On a terminal it needs none.
	if signedIn, err := signIn.Execute(t.Context(), usecases.SignInToAgentInput{Terminal: domain.Terminal{In: strings.NewReader("right\n"), Out: t.Output(), Err: t.Output()}}); err != nil || !signedIn {
		t.Errorf("on a terminal: %v, %v", signedIn, err)
	}
	if shown, err := usecases.NewShowSignInUseCase(l.kept, codex).Execute(); err != nil || shown.Agent != "Codex" || shown.At.IsZero() {
		t.Errorf("qbs says %+v, %v", shown, err)
	}
}
