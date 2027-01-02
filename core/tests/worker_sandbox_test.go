package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	shared "github.com/apourman/qbs/core/shared/domain"
	standins "github.com/apourman/qbs/tools/testkit/sandboxes"
)

// aWorkerInARealSandbox gives a made-up project to workers in sandboxes. They are the stand-in
// for Claude, which needs no sign-in, so what is tried is everything around it.
func aWorkerInARealSandbox(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize) {
	dir := t.TempDir()
	project := lanes.Project{Name: "Harbor", Code: filepath.Join(dir, "Harbor")}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Sam", "-c", "user.email=sam@example.com"}, args...)...)
		cmd.Dir = project.Code
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.MkdirAll(project.Code, 0o755); err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "next")
	for name, text := range map[string]string{"main.txt": "one\n", "check.sh": "#!/bin/sh\ngrep -q crane main.txt\n"} {
		if err := os.WriteFile(filepath.Join(project.Code, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-A")
	git("commit", "-qm", "Start")

	signIns := lanefiles.SignIns{Dir: filepath.Join(dir, "sign-ins")}
	kept, shift := &lanefiles.Folder{Dir: filepath.Join(dir, "lanes")}, &lanefiles.Shift{}
	code := &lanefiles.Code{Folder: kept, Server: projectfiles.Forgejo{}}
	rooms := roomsIn(dir, sandboxes, size, nil)
	agent := lanefiles.Claude{Sandboxes: sandboxes, SignIns: signIns}
	name := project.Sandbox(1)
	// The sandbox that the first worker finds has the stand-in in place of the real one.
	if _, err := rooms.Open(ctx, project, "Claude", name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rooms.Remove(context.Background(), name); err != nil {
			t.Error(err)
		}
	})
	if err := sandboxes.Run(ctx, name, shared.SandboxCommand{Administrator: true, In: bytes.NewReader(standins.Build(t, "claude", "linux")),
		Args: []string{"sh", "-c", "rm -f /usr/local/bin/claude; cat >/usr/local/bin/claude; chmod 755 /usr/local/bin/claude"}}); err != nil {
		t.Fatal(err)
	}
	work := func(item string, task ...string) (string, lanes.Worker) {
		t.Helper()
		started, err := workers.NewStartWorkerUseCase(kept, shift, lanes.Agents{agent}, nil).Execute(workers.StartWorkerInput{Project: project, Item: item, Title: "Add a crane", Task: strings.Join(task, "\n")})
		if err != nil || started.Refusal != "" {
			t.Fatal(started.Refusal, err)
		}
		began := time.Now()
		if _, err := workers.NewRunWorkerUseCase(kept, shift, &lanefiles.Calls{}, code, rooms, deskOf(filepath.Join(dir, "no-backlog")), lanes.Agents{agent}).Execute(workers.RunWorkerInput{Project: project, ID: started.Worker.ID}); err != nil {
			t.Fatal(err)
		}
		shown, err := workers.NewShowItemUseCase(kept, shift).Execute(workers.ShowItemInput{Project: project, Item: item})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("the worker on %s took %.1f s", item, time.Since(began).Seconds())
		return started.Worker.ID, shown.Worker
	}
	const checked = `!report {"summary": "Built.", "checked": ["check.sh passes"], "left": []}`

	if _, worker := work("001-crane", checked); worker.Trouble.Help != lanes.SignIn {
		t.Errorf("one that is not signed in: %+v", worker)
	}
	// The user signs in on a terminal, which a test has not. This is the mark the stand-in leaves.
	if err := os.WriteFile(filepath.Join(signIns.Dir, "claude", "signed-in"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	id, worker := work("001-crane",
		"!run echo crane >>main.txt && sh check.sh && sudo touch /installed && mkdir -p node_modules && touch node_modules/kept",
		// Nothing of this computer is here but the sign-in, the kit, and what Claude keeps of this project, which has no notes.
		"!run test -z \"$(findmnt -rno TARGET -t virtiofs | grep -vx -e /sign-in/claude -e /home/worker/.own-claude -e /qbs-kit -e /.msb)\"",
		// Reserving space fills the disk at once, and more comes while the worker is at it.
		"!run fallocate -l 3G /home/worker/big && for i in $(seq 60); do [ \"$(df -m --output=size / | tail -1)\" -gt 12000 ] && break; sleep 1; done; df -m --output=size / | tail -1 | awk '{ exit $1 < 12000 }' && rm /home/worker/big",
		// So does more memory.
		"!run python3 -c 'import time; held = bytearray(830 << 20); [time.sleep(1) for _ in range(60) if int(open(\"/proc/meminfo\").readline().split()[1]) < 1700000]; assert int(open(\"/proc/meminfo\").readline().split()[1]) > 1700000'",
		checked)
	if worker.State != lanes.Finished || len(worker.Changes) != 1 || worker.Changes[0] != (lanes.Change{Path: "main.txt", Kind: lanes.Changed, Added: 1}) {
		t.Fatalf("it ended as %+v", worker)
	}
	brought, err := workers.NewBringInWorkUseCase(kept, shift, code, &lanefiles.Servers{}).Execute(ctx, workers.BringInWorkInput{Project: project, ID: id})
	if err != nil || brought.Done == nil {
		t.Fatalf("bringing it in: %+v, %v", brought, err)
	}
	if got, err := os.ReadFile(filepath.Join(project.Code, "main.txt")); err != nil || strings.ReplaceAll(string(got), "\r\n", "\n") != "one\ncrane\n" {
		t.Errorf("the project's file says %q, %v", got, err)
	}
	if said := git("status", "--porcelain"); said != "" {
		t.Errorf("the folder is not what its history says: %s", said)
	}
	// The next one has the tools of the first, and starts from what came in.
	if _, worker := work("002-rope", "!run test -f /installed && test -f node_modules/kept && sh check.sh", checked); worker.State != lanes.Finished || worker.Made != "" {
		t.Errorf("the next one: %+v", worker)
	}
	if all, err := rooms.Kept(ctx); err != nil || all[name] {
		t.Errorf("a sandbox whose worker ended still runs: %v, %v", all, err)
	}

	// The project keeps its pictures with Git LFS, and this computer has one of the two. This test uses the
	// real Git LFS in the sandbox alone.
	pointer := func(text string) string {
		return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%x\nsize %d\n", sha256.Sum256([]byte(text)), len(text))
	}
	stored := func(text string) string {
		return filepath.Join(project.Code, ".git", "lfs", "objects", filepath.FromSlash(lanes.LargeFile{SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(text)))}.At()))
	}
	if err := os.MkdirAll(filepath.Dir(stored("a ship")), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{stored("a ship"): "a ship", filepath.Join(project.Code, ".gitattributes"): "*.png filter=lfs diff=lfs merge=lfs -text\n",
		filepath.Join(project.Code, "ship.png"): pointer("a ship"), filepath.Join(project.Code, "far.png"): pointer("far away")} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-A")
	git("commit", "-qm", "Pictures")
	id, worker = work("004-hull", `!run test "$(cat ship.png)" = "a ship" && grep -q ^version far.png && git lfs ls-files | grep -q ship.png`,
		// A file that is not there is no error for Git, and nothing is asked for it.
		`!run rm far.png ship.png && git checkout -q -- far.png ship.png && grep -q ^version far.png && test "$(cat ship.png)" = "a ship"`,
		// It may use Git as it likes, and another branch shows the same.
		`!run printf 'a hull' >hull.png && git add -A && git -c user.name=w -c user.email=w@localhost commit -qm hull && git checkout -q HEAD~1 && git checkout -q work && test "$(cat hull.png)" = "a hull"`,
		`!run printf ' with sails' >>ship.png`, checked)
	if worker.State != lanes.Finished || len(worker.Changes) != 2 {
		t.Fatalf("with large files it ended as %+v", worker)
	}
	if brought, err := workers.NewBringInWorkUseCase(kept, shift, code, &lanefiles.Servers{}).Execute(ctx, workers.BringInWorkInput{Project: project, ID: id}); err != nil || brought.Merged.Brought.Large != 2 {
		t.Fatalf("bringing in large files: %+v, %v", brought, err)
	}
	for _, text := range []string{"a hull", "a ship with sails"} {
		if got, err := os.ReadFile(stored(text)); err != nil || string(got) != text {
			t.Errorf("the project's large file says %q, %v", got, err)
		}
	}
	if got := git("show", "HEAD:hull.png"); got != strings.TrimSpace(pointer("a hull")) {
		t.Errorf("the history has %q", got)
	}
	if _, worker := work("005-keel", `!run test "$(cat hull.png)" = "a hull" && test "$(cat ship.png)" = "a ship with sails"`, checked); worker.State != lanes.Finished || worker.Made != "" {
		t.Errorf("the one after: %+v", worker)
	}

	// A command that hangs is ended, and the agent that waits for it goes on.
	started, err := workers.NewStartWorkerUseCase(kept, shift, lanes.Agents{agent}, nil).Execute(workers.StartWorkerInput{Project: project, Item: "003-mast", Title: "Add a mast",
		Task: strings.Join([]string{"!try trap '' TERM; while :; do sleep 1; done", "!run echo mast >mast.txt", "!say It stands.", "!wait"}, "\n")})
	if err != nil || started.Refusal != "" {
		t.Fatal(started.Refusal, err)
	}
	id = started.Worker.ID
	reaches := func(what string) {
		t.Helper()
		for range 60 {
			if w, _ := kept.Worker(project, id); len(w.Steps) > 0 && strings.HasPrefix(w.Steps[len(w.Steps)-1].Text, what) {
				return
			}
			time.Sleep(time.Second)
		}
		w, _ := kept.Worker(project, id)
		t.Fatalf("it never came to %q: %+v", what, w)
	}
	run := workers.NewRunWorkerUseCase(kept, shift, &lanefiles.Calls{}, code, rooms, deskOf(filepath.Join(dir, "no-backlog")), lanes.Agents{agent})
	over := make(chan error, 1)
	go func() { _, err := run.Execute(workers.RunWorkerInput{Project: project, ID: id}); over <- err }()
	reaches("Ran trap")
	time.Sleep(time.Second)
	if refusal, err := workers.NewEndCommandUseCase(kept, shift, rooms).Execute(ctx, workers.EndCommandInput{Project: project, ID: id}); refusal != "" || err != nil {
		t.Fatalf("ending the command: %s, %v", refusal, err)
	}
	reaches("It stands.")
	began := time.Now()
	_, _ = workers.NewStopWorkerUseCase(kept, shift).Execute(workers.StopWorkerInput{Project: project, ID: id})
	if err := <-over; err != nil {
		t.Fatal(err)
	}
	t.Logf("stopping it took %.1f s", time.Since(began).Seconds())
	stopped, err := kept.Worker(project, id)
	if err != nil || stopped.State != lanes.Stopped || len(stopped.Changes) != 1 || time.Since(began) > 20*time.Second {
		t.Errorf("a stopped one: %+v, %v", stopped, err)
	}
	// A qbs that is killed leaves the sandbox running, with work in it that nobody saved.
	if err := rooms.Again(ctx, name); err != nil {
		t.Fatal(err)
	}
	if err := sandboxes.Run(ctx, name, shared.SandboxCommand{Args: []string{"sh", "-c", "echo sail >sail.txt"}, Folder: lanes.Copy}); err != nil {
		t.Fatal(err)
	}
	if _, err := kept.Update(project, id, func(w *lanes.Worker) bool { w.State, w.Sandbox = lanes.Working, name; return true }); err != nil {
		t.Fatal(err)
	}
	began = time.Now()
	if err := workers.NewTidyLanesUseCase(kept, shift, &lanefiles.Calls{}, code, rooms, lanefiles.Booths{Rooms: rooms}).Execute(ctx, dir); err != nil {
		t.Fatal(err)
	}
	t.Logf("saving what a killed qbs left took %.1f s", time.Since(began).Seconds())
	if w, err := kept.Worker(project, id); err != nil || !w.CutOff() || len(w.Changes) != 2 {
		t.Errorf("one whose qbs was killed: %+v, %v", w, err)
	}
	if all, err := rooms.Kept(ctx); err != nil || all[name] {
		t.Errorf("its sandbox still runs: %v, %v", all, err)
	}
}
