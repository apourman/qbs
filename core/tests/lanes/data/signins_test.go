package data_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/lanes/data"
	"github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ranOut has the sign-in be refused until Claude starts where it can write it, or for good.
func (l lane) ranOut(how string) {
	l.Helper()
	if err := os.WriteFile(filepath.Join(l.home, "sign-ins", "claude", "ran-out"), []byte(how), 0o600); err != nil {
		l.Fatal(err)
	}
}

func TestNoProjectReachesWhatIsKeptForAnother(t *testing.T) {
	l := newLane(t)
	other := domain.Project{Name: "lighthouse", Code: filepath.Join(l.home, "repos", "lighthouse")}
	owner := map[string]string{}
	for _, project := range []domain.Project{l.project, other} {
		if _, err := l.rooms.Open(t.Context(), project, "Claude", project.Sandbox(1)); err != nil {
			t.Fatal(err)
		}
		if err := (data.Booths{Rooms: l.rooms}).Open(t.Context(), project); err != nil {
			t.Fatal(err)
		}
	}
	made, err := l.rooms.Sandboxes.List(t.Context())
	if err != nil || len(made) != 4 {
		t.Fatalf("there are %+v, %v", made, err)
	}
	signIns := filepath.Join(l.home, "sign-ins")
	for _, sandbox := range made {
		own := 0
		for _, folder := range sandbox.Folders {
			switch {
			case folder.Here == filepath.Join(signIns, "claude"):
				if folder.Write {
					t.Errorf("%s can write the sign-in that all share", sandbox.Name)
				}
			case strings.HasPrefix(folder.Here, filepath.Join(signIns, "claude-own")+string(filepath.Separator)):
				own++
				if whose := owner[folder.Here]; whose != "" {
					t.Errorf("%s and %s share %s", whose, sandbox.Name, folder.Here)
				}
				owner[folder.Here] = sandbox.Name
			case strings.HasPrefix(signIns, folder.Here) || strings.HasPrefix(folder.Here, signIns):
				t.Errorf("%s has %s", sandbox.Name, folder.Here)
			}
		}
		if own != 1 {
			t.Errorf("%s has %+v", sandbox.Name, sandbox.Folders)
		}
	}
}

func TestAChatMadeWithASignInItCouldWriteIsMadeAnew(t *testing.T) {
	l := newLane(t)
	booths := data.Booths{Rooms: l.rooms}
	if err := booths.Open(t.Context(), l.project); err != nil {
		t.Fatal(err)
	}
	made, err := l.rooms.Sandboxes.List(t.Context())
	if err != nil || len(made) != 1 {
		t.Fatalf("there are %+v, %v", made, err)
	}
	// As a qbs before this one made it.
	old := shared.Sandbox{Name: made[0].Name, Folders: made[0].Folders}
	for i := range old.Folders {
		old.Folders[i].Write = true
	}
	if err := l.rooms.Remove(t.Context(), old.Name); err != nil {
		t.Fatal(err)
	}
	if err := l.rooms.Sandboxes.Start(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	if err := booths.Open(t.Context(), l.project); err != nil {
		t.Fatal(err)
	}
	made, err = l.rooms.Sandboxes.List(t.Context())
	if err != nil || len(made) != 1 {
		t.Fatalf("there are %+v, %v", made, err)
	}
	for _, folder := range made[0].Folders {
		if filepath.Base(folder.Here) == "claude" && folder.Write {
			t.Errorf("it can still write the sign-in: %+v", made[0].Folders)
		}
	}
}

func TestASignInThatRanOutIsRenewedAndTheWorkGoesOn(t *testing.T) {
	l := newLane(t)
	l.ranOut("")
	worker, _ := l.run(l.start("012-crane", "!run echo four >>main.txt", allChecked))
	if worker.State != domain.Finished || len(worker.Changes) != 1 {
		t.Fatalf("it ended as %+v", worker)
	}
	said := ""
	for _, step := range worker.Steps {
		said += step.Text + "\n"
	}
	if strings.Count(said, "ran out, so it is renewed") != 1 || strings.Contains(said, "Failed to authenticate") {
		t.Errorf("its steps are:\n%s", said)
	}
	if kept, err := l.rooms.Kept(t.Context()); err != nil || len(kept) != 1 {
		t.Errorf("there are %v, %v: only its own should be left", kept, err)
	}
}

// Claude says it in other words when the sign-in is that of a Console account.
func TestASignInOfAConsoleAccountThatRanOutIsRenewed(t *testing.T) {
	l := newLane(t)
	signIns := filepath.Join(l.home, "sign-ins", "claude")
	if err := os.Remove(filepath.Join(signIns, "signed-in")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(signIns, "configs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(signIns, "configs", "default.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l.ranOut("")
	worker, _ := l.run(l.start("012-crane", "!run echo four >>main.txt", allChecked))
	said := ""
	for _, step := range worker.Steps {
		said += step.Text + "\n"
	}
	if worker.State != domain.Finished || strings.Count(said, "ran out, so it is renewed") != 1 || strings.Contains(said, "EROFS") {
		t.Fatalf("it ended as %+v", worker)
	}
}

func TestASignInThatCannotBeRenewedIsForTheUser(t *testing.T) {
	l := newLane(t)
	l.ranOut("for good")
	id := l.start("012-crane", "!run echo four >>main.txt", allChecked)
	if worker, _ := l.run(id); worker.State != domain.Failed || worker.Trouble.Help != domain.SignIn {
		t.Fatalf("it ended as %+v", worker)
	}
	// Once they signed in, it goes on.
	l.ranOut("")
	if told, err := usecases.NewTellWorkerUseCase(l.kept, l.shift, nil).Execute(usecases.TellWorkerInput{Project: l.project, ID: id, CarryOn: true}); err != nil || told.Refusal != "" {
		t.Fatal(told.Refusal, err)
	}
	if worker, _ := l.run(id); worker.State != domain.Finished {
		t.Errorf("after they signed in it ended as %+v", worker)
	}
}

// noRoom are sandboxes on a computer without memory for the one that renews.
type noRoom struct{ shared.Sandboxes }

func (n noRoom) Start(ctx context.Context, sandbox shared.Sandbox) error {
	if sandbox.Name == "qbs-renew" {
		return shared.NoRoom("There is no room.")
	}
	return n.Sandboxes.Start(ctx, sandbox)
}

func TestWorkWaitsForTheUserWhenNothingCanRenewTheSignIn(t *testing.T) {
	l := newLane(t)
	l.ranOut("")
	l.agent.Sandboxes = noRoom{l.agent.Sandboxes}
	if worker, _ := l.run(l.start("012-crane", "!run echo four >>main.txt", allChecked)); !worker.CutOff() || !strings.Contains(worker.Trouble.Text, "There is no room.") {
		t.Errorf("it ended as %+v", worker)
	}
}

func TestAChatAnswersWhatItWasToldWhileTheSignInHadRunOut(t *testing.T) {
	l := newLane(t)
	l.ranOut("")
	if err := (data.Booths{Rooms: l.rooms}).Open(t.Context(), l.project); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	talk := says(ctx, "!say Good morning.")
	took, ended, said := 0, 0, ""
	talk.Heard = func(heard domain.Heard) {
		if heard.Took {
			took++
		}
		if heard.Step.Said {
			said += heard.Step.Text
		}
		if heard.Ended {
			ended++
			cancel()
		}
	}
	_ = l.agent.Converse(ctx, l.project.ChatSandbox(), talk)
	if took != 1 || ended != 1 || said != "Good morning." {
		t.Errorf("it took %d messages, ended %d turns and said %q", took, ended, said)
	}
}
