package data_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/core/lanes/data"
	"github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// reaches waits until the worker called id did or said what.
func (l lane) reaches(id, what string) {
	l.Helper()
	if !machine.Until(func() bool {
		steps := l.worker(id).Steps
		return len(steps) > 0 && steps[len(steps)-1].Text == what
	}) {
		l.Fatalf("it never reached %q: %+v", what, l.worker(id))
	}
}

// killedQbs takes away what a qbs knows while its worker works, as a crash does, and has l be
// another one over what is on the disk.
func (l *lane) killedQbs(id string, over <-chan struct{}) {
	l.Helper()
	copied := func() {
		if err := os.CopyFS(filepath.Join(l.home, "after"), os.DirFS(filepath.Join(l.home, "lanes"))); err != nil {
			l.Fatal(err)
		}
	}
	if machine.Until(func() bool { return l.worker(id).Sandbox != "" }); l.worker(id).Session == "" {
		l.Fatalf("it is %+v", l.worker(id))
	}
	copied()
	// The sandbox is left as the worker had it, and the first qbs writes to the lanes of its own.
	l.shift.End(l.project, id)
	<-over
	if err := l.rooms.Again(l.Context(), l.project.Sandbox(1)); err != nil {
		l.Fatal(err)
	}
	l.kept = &data.Folder{Dir: filepath.Join(l.home, "after")}
	l.shift, l.calls, l.code = &data.Shift{Workers: l.kept.Workers}, &data.Calls{}, &data.Code{Folder: l.kept, Server: projectfiles.Forgejo{}}
}

// TestAQbsThatWasKilledLosesNoWork takes away what a qbs knows while its worker works, as a crash
// does, and starts another one over what is on the disk.
func TestAQbsThatWasKilledLosesNoWork(t *testing.T) {
	l := newLane(t)
	id := l.start("012-crane", "!run echo half >half.txt", "!say Half of it.", "!wait")
	over := make(chan struct{})
	go func() { defer close(over); l.run(id) }()
	l.reaches(id, "Half of it.")
	if _, err := l.kept.UpdateChat(l.project, func(c *domain.Chat) { c.Say("Build it", 0); c.Hear(); c.Took() }); err != nil {
		t.Fatal(err)
	}
	l.killedQbs(id, over)

	if shown, err := usecases.NewShowItemUseCase(l.kept, l.shift).Execute(usecases.ShowItemInput{Project: l.project, Item: "012-crane"}); err != nil || !shown.Worker.CutOff() || l.worker(id).State != domain.Working {
		t.Errorf("before it is looked after: %+v, %v", shown.Worker, err)
	}
	if err := usecases.NewTidyLanesUseCase(l.kept, l.shift, l.calls, l.code, l.rooms, data.Booths{Rooms: l.rooms}).Execute(t.Context(), filepath.Dir(l.project.Code)); err != nil {
		t.Fatal(err)
	}
	if kept, err := l.rooms.Kept(t.Context()); err != nil || kept[l.project.Sandbox(1)] {
		t.Errorf("its sandbox still runs: %v, %v", kept, err)
	}
	if w := l.worker(id); !w.CutOff() || len(w.Changes) != 1 || w.Changes[0].Path != "half.txt" || w.Sandbox != "" {
		t.Fatalf("it is %+v", w)
	}
	if chat, err := l.kept.Chat(l.project); err != nil || chat.Trouble.Help != domain.CarryOn || !strings.Contains(strings.Join(chat.Unheard, "\n"), "Worker 1 was interrupted.") {
		t.Errorf("the chat is %+v, %v", chat, err)
	}
	// Another worker has the sandbox meanwhile, and the first one goes on from what it had made.
	l.run(l.start("013-rope", "!run echo rope >rope.txt", allChecked))
	if told, err := usecases.NewTellWorkerUseCase(l.kept, l.shift, nil).Execute(usecases.TellWorkerInput{Project: l.project, ID: id, CarryOn: true}); err != nil || told.Refusal != "" {
		t.Fatal(told.Refusal, err)
	}
	if w, _ := l.run(id); w.State != domain.Finished || len(w.Changes) != 1 || w.Changes[0].Path != "half.txt" {
		t.Errorf("then it is %+v", w)
	}
}

func TestAUsedUpPlanCutsAWorkerOffAndItGoesOnAfterIt(t *testing.T) {
	l := newLane(t)
	id := l.start("012-crane", "!run echo one >crane.txt", "!later !run echo two >>crane.txt", "!later "+allChecked, "!limit 3600")
	w, ended := l.run(id)
	if left := time.Until(w.Trouble.Until); !w.CutOff() || left < 50*time.Minute || left > time.Hour || w.Made == "" || ended != nil {
		t.Fatalf("it is %+v", w)
	}
	if said := w.Steps[len(w.Steps)-2].Text; strings.Contains(said, "hit your") {
		t.Errorf("Claude's own words stand beside qbs's: %s", said)
	}
	if told, err := usecases.NewTellWorkerUseCase(l.kept, l.shift, nil).Execute(usecases.TellWorkerInput{Project: l.project, ID: id, CarryOn: true}); err != nil || told.Refusal != "" {
		t.Fatal(told.Refusal, err)
	}
	if w, _ = l.run(id); w.State != domain.Finished || w.WaitsForCheck() {
		t.Fatalf("after it: %+v", w)
	}
	l.bringIn(id)
	l.says("crane.txt", "one\ntwo\n")
}

func TestACommandThatHangsIsEndedAndItsWorkerGoesOn(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a sandbox has Linux, whose list of programs the stand-in for one needs too")
	}
	l := newLane(t)
	// The first command listens to nobody.
	id := l.start("012-crane", "!try trap '' TERM; while :; do sleep 0.1; done", "!say On with it.", "!run echo crane >crane.txt", allChecked)
	over := make(chan domain.Worker)
	go func() { w, _ := l.run(id); over <- w }()
	l.reaches(id, "Ran trap '' TERM; while :; do sleep 0.1; done")
	end := usecases.NewEndCommandUseCase(l.kept, l.shift, l.rooms)
	in := usecases.EndCommandInput{Project: l.project, ID: id}
	if !machine.Until(func() bool {
		refusal, err := end.Execute(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		return refusal == ""
	}) {
		t.Fatal("there is no command to end")
	}
	if w := <-over; w.State != domain.Finished || len(w.Changes) != 1 {
		t.Errorf("it is %+v", w)
	}
	if refusal, err := end.Execute(t.Context(), in); refusal == "" || err != nil {
		t.Errorf("one that ended has a command: %v", err)
	}
}

func TestAQuestionThatWasWrittenBeforeAQbsWasKilledStillReachesTheChat(t *testing.T) {
	l := newLane(t)
	id := l.start("012-crane", "!run echo half >half.txt", `!report {"question": "Which colour?"}`, "!say Half of it.", "!wait")
	over := make(chan struct{})
	go func() { defer close(over); l.run(id) }()
	l.reaches(id, "Half of it.")
	l.killedQbs(id, over)
	woken := make(chan struct{}, 1)
	l.calls.Run = func(context.Context, domain.Project, <-chan struct{}) error { woken <- struct{}{}; return nil }
	if err := usecases.NewTidyLanesUseCase(l.kept, l.shift, l.calls, l.code, l.rooms, data.Booths{Rooms: l.rooms}).Execute(t.Context(), filepath.Dir(l.project.Code)); err != nil {
		t.Fatal(err)
	}
	if w := l.worker(id); w.State != domain.Asking || w.Report.Question != "Which colour?" || w.Made == "" {
		t.Errorf("it is %+v", w)
	}
	select {
	case <-woken:
	case <-time.After(machine.Patience):
		t.Error("the chat was not woken")
	}
	if chat, err := l.kept.Chat(l.project); err != nil || !strings.Contains(strings.Join(chat.Unheard, "\n"), "Worker 1 asks") {
		t.Errorf("the chat is %+v, %v", chat, err)
	}
}
