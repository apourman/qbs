package tests

import (
	"context"
	"io"
	"net/http"
	"net/url"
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
	"github.com/apourman/qbs/tools/testkit/machine"
)

// withADatabase installs Docker, starts a database in it and then a server that asks that for
// what it answers with.
const withADatabase = `set -e
command -v docker >/dev/null || { sudo apt-get update -q && sudo apt-get install -y -q --no-install-recommends docker.io docker-cli; } >/dev/null 2>&1
sudo dockerd >/tmp/dockerd.log 2>&1 &
until sudo docker info >/dev/null 2>&1; do sleep 1; done
sudo docker start db >/dev/null 2>&1 || sudo docker run -d --name db -e POSTGRES_HOST_AUTH_METHOD=trust postgres:17-alpine >/dev/null
until sudo docker exec db pg_isready -h 127.0.0.1 -q; do sleep 1; done
sudo docker exec db psql -U postgres -tAc "select 'from the database'" >answer.txt
exec python3 -m http.server "$PORT"`

// aServerInARealSandbox opens a made-up project at its address: plain web files, then a server of
// its own with a database in Docker.
func aServerInARealSandbox(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize) {
	dir := t.TempDir()
	project := lanes.Project{Name: "Harbor", Code: filepath.Join(dir, "Harbor")}
	if err := os.MkdirAll(project.Code, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Sam", "-c", "user.email=sam@example.com"}, args...)...)
		cmd.Dir = project.Code
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	save := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(project.Code, "index.html"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-qm", text)
	}
	git("init", "-q", "-b", "next")
	save("one")

	kept, on := &lanefiles.Folder{Dir: filepath.Join(dir, "lanes")}, &lanefiles.Servers{}
	rooms := roomsIn(dir, sandboxes, size, nil)
	stages := lanefiles.Stages{Rooms: rooms, Disks: filepath.Join(dir, "disks")}
	serve := workers.NewServeProjectUseCase(kept, on, stages, &lanefiles.Code{Folder: kept, Server: projectfiles.Forgejo{}}, rooms)
	stop := workers.NewStopServingUseCase(kept, on)
	t.Cleanup(func() {
		on.Close()
		if err := workers.NewClearLaneUseCase(kept, &lanefiles.Shift{}, &lanefiles.Calls{}, rooms, on, stages).Execute(context.Background(), project); err != nil {
			t.Error(err)
		}
		all, _ := sandboxes.List(context.Background())
		for _, sandbox := range all {
			if project.Serves(sandbox.Name) {
				if err := rooms.Remove(context.Background(), sandbox.Name); err != nil {
					t.Error(err)
				}
			}
		}
	})
	starts := func(command string, listens int) string {
		t.Helper()
		settled := make(chan lanes.Serving, 1)
		began := time.Now()
		go func() {
			if err := serve.Execute(workers.ServeProjectInput{Project: project, Command: command, Listens: listens, Settled: func(s lanes.Serving) { settled <- s }}); err != nil {
				t.Error(err)
			}
		}()
		serving := <-settled
		if serving.State != lanes.Up {
			t.Fatalf("it came to %+v", serving)
		}
		t.Logf("running after %.1f s", time.Since(began).Seconds())
		return serving.Address
	}
	// The name in the address is this computer's in a browser, and not for everything else.
	get := func(address, path string) string {
		at, err := url.Parse(address)
		if err != nil {
			return err.Error()
		}
		request, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+at.Port()+path, nil)
		if err != nil {
			return err.Error()
		}
		request.Host = at.Host
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		if err != nil {
			return err.Error()
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return response.Status + " " + string(body)
	}

	address := starts("", 0)
	if got := get(address, "/"); got != "200 OK one" {
		t.Errorf("plain web files: %s", got)
	}
	for _, path := range []string{"/.git/config", "/.GIT/config", "/none"} {
		if got := get(address, path); !strings.HasPrefix(got, "404") {
			t.Errorf("%s: %s", path, got)
		}
	}
	all, err := sandboxes.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, sandbox := range all {
		if project.Serves(sandbox.Name) && len(sandbox.Folders) > 0 {
			t.Errorf("what serves it sees folders of this computer: %+v", sandbox.Folders)
		}
	}
	at, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"qbs.localhost", "localhost", "127.0.0.1"} {
		if got := get("http://"+name+":"+at.Port()+"/", "/"); !strings.HasPrefix(got, "403") {
			t.Errorf("asked for as %s: %s", name, got)
		}
	}
	save("two")
	on.Changed(project)
	if !machine.Until(func() bool { return get(address, "/") == "200 OK two" }) {
		t.Fatalf("new work does not show: %s", get(address, "/"))
	}

	again := starts(withADatabase, 3000)
	if got := get(again, "/answer.txt"); again != address || got != "200 OK from the database\n" {
		t.Errorf("a server with a database at %s, after %s: %s", again, address, got)
	}
	// New work starts it again, and what Docker kept is still there.
	save("three")
	on.Changed(project)
	if !machine.Until(func() bool { return get(address, "/") == "200 OK three" }) {
		shown, _ := workers.NewShowServedUseCase(kept, on).Execute(project)
		t.Fatalf("new work does not show with a database: %+v", shown)
	}
	if err := stop.Execute(workers.StopServingInput{Project: project}); err != nil {
		t.Fatal(err)
	}
	if got := get(address, "/"); strings.HasPrefix(got, "200") {
		t.Errorf("after stopping it still answers: %s", got)
	}
	all, err = sandboxes.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, sandbox := range all {
		if project.Serves(sandbox.Name) && sandbox.Running {
			t.Errorf("%s still runs", sandbox.Name)
		}
	}
}
