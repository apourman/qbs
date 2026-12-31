package tests

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sandboxfiles "github.com/apourman/qbs/core/sandboxes/data"
	"github.com/apourman/qbs/core/sandboxes/domain"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// TestARealSandbox makes sandboxes ready in a folder of its own and uses them. That downloads
// about 0.9 GB and takes 3 GB of memory for some minutes, so it runs only when asked to, as
// .github/workflows/sandbox.yml does.
func TestARealSandbox(t *testing.T) {
	if os.Getenv("QBS_TEST_SANDBOXES") == "" {
		t.Skip("no real sandbox is started; set QBS_TEST_SANDBOXES=1 on a computer that can run them")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Minute)
	defer cancel()
	made := files.Microsandbox{Dir: filepath.Join(t.TempDir(), "s")}
	maker := sandboxfiles.NewMaker(made)
	if lack := maker.Lacks(); lack != "" {
		t.Fatalf("this computer cannot run sandboxes: %s", lack.Help().What)
	}
	t.Cleanup(func() {
		if err := maker.Remove(context.Background()); err != nil {
			t.Error("removing everything:", err)
		}
		if _, err := os.Stat(made.Dir); err == nil {
			t.Error("the folder of the sandboxes is still there")
		}
	})
	timed := func(what string, do func() error) time.Duration {
		t.Helper()
		began := time.Now()
		if err := do(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		took := time.Since(began)
		t.Logf("%s took %.1f s", what, took.Seconds())
		return took
	}
	timed("fetching", func() error { return maker.Fetch(ctx, func(int) {}) })
	timed("preparing", func() error { return maker.Prepare(ctx, func(int) {}) })
	timed("trying", func() error { return maker.Try(ctx) })
	if ready, err := maker.Ready(); ready != domain.Current || err != nil {
		t.Fatalf("after setting up: %q, %v", ready, err)
	}

	small := shared.SandboxSize{Memory: 1, MostMemory: 2, Disk: 8}
	sandboxes := &files.Counted{Sandboxes: made, Memory: files.MemoryHere, Size: func() (shared.SandboxSize, error) { return small, nil }}
	in := func(name, script string, administrator bool) (string, error) {
		var said bytes.Buffer
		err := sandboxes.Run(ctx, name, shared.SandboxCommand{Args: []string{"bash", "-c", script}, Administrator: administrator, Out: &said, Err: &said})
		return strings.TrimSpace(said.String()), err
	}

	read, write := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(read, "kept"), []byte("as it was"), 0o600); err != nil {
		t.Fatal(err)
	}
	timed("starting the first", func() error {
		return sandboxes.Start(ctx, shared.Sandbox{Name: "first", Folders: []shared.SharedFolder{{Here: read, Inside: "/read"}, {Here: write, Inside: "/write", Write: true}}})
	})
	if took := timed("starting the second", func() error { return sandboxes.Start(ctx, shared.Sandbox{Name: "second"}) }); took > 20*time.Second {
		t.Errorf("a second sandbox took %s", took)
	}

	t.Run("reads a folder it may only read", func(t *testing.T) {
		if said, err := in("first", "cat /read/kept", false); said != "as it was" || err != nil {
			t.Errorf("reading: %q, %v", said, err)
		}
		said, _ := in("first", `id -u; mount -o remount,rw /read; echo changed >/read/kept; touch /read/new; rm -f /read/kept
			mkdir /again; mount -t virtiofs "$(findmnt -no SOURCE /read)" /again; echo changed >/again/kept; touch /again/new`, true)
		if !strings.HasPrefix(said, "0") || !strings.Contains(said, "Read-only file system") {
			t.Errorf("the administrator was not refused: %s", said)
		}
		entries, err := os.ReadDir(read)
		if err != nil || len(entries) != 1 {
			t.Errorf("the folder now holds %v, %v", entries, err)
		}
		if kept, err := os.ReadFile(filepath.Join(read, "kept")); string(kept) != "as it was" || err != nil {
			t.Errorf("the file now says %q, %v", kept, err)
		}
	})
	t.Run("writes to one it may write to", func(t *testing.T) {
		if said, err := in("first", "echo made >/write/new", false); err != nil {
			t.Fatalf("%s, %v", said, err)
		}
		if got, err := os.ReadFile(filepath.Join(write, "new")); string(got) != "made\n" || err != nil {
			t.Errorf("here it says %q, %v", got, err)
		}
	})
	t.Run("reaches the internet and nothing near", func(t *testing.T) {
		if said, err := in("first", "curl -sS -m 30 -o /dev/null https://github.com", false); err != nil {
			t.Errorf("the internet: %s, %v", said, err)
		}
		const secret = "from this computer"
		listener, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, secret) })}
		go func() { _ = server.Serve(listener) }()
		defer server.Close()
		_, port, _ := net.SplitHostPort(listener.Addr().String())
		addresses, err := net.InterfaceAddrs()
		if err != nil {
			t.Fatal(err)
		}
		tried := 0
		near := []string{"host.microsandbox.internal"}
		for _, address := range addresses {
			if ip := address.(*net.IPNet).IP; ip.IsGlobalUnicast() {
				near = append(near, ip.String())
			}
		}
		for _, host := range near {
			url := "http://" + net.JoinHostPort(host, port)
			if ip := net.ParseIP(host); ip != nil {
				// Whoever is in the network of this computer finds it there.
				resp, err := http.Get(url)
				if err != nil {
					t.Logf("%s does not answer here either", host)
					continue
				}
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if string(body) != secret {
					t.Fatalf("%s says %q", host, body)
				}
				tried++
			}
			if said, _ := in("first", "curl -s -g -m 5 "+url, true); strings.Contains(said, secret) {
				t.Errorf("the sandbox reached %s", host)
			}
		}
		if tried == 0 {
			t.Error("this computer is in no network, so nothing was shown")
		}
	})
	t.Run("grows while it runs", func(t *testing.T) {
		if err := sandboxes.Resize(ctx, "first", 2, 10); err != nil {
			t.Fatal(err)
		}
		said, err := in("first", `for i in $(seq 40); do [ "$(awk '/MemTotal/{print $2}' /proc/meminfo)" -gt 1700000 ] && break; sleep 0.25; done; awk '/MemTotal/{print $2}' /proc/meminfo; df -k --output=size / | tail -1`, false)
		var memory, disk int
		if _, scanned := fmt.Sscan(said, &memory, &disk); scanned != nil || err != nil || memory < 1700000 || disk < 9<<20 {
			t.Errorf("it has %q, %v", said, err)
		}
	})
	t.Run("counts what runs", func(t *testing.T) {
		all, err := sandboxes.List(ctx)
		if err != nil || len(all) != 2 || !all[0].Running || !all[1].Running || all[0].MemoryMB+all[1].MemoryMB != 3072 {
			t.Errorf("there are %+v, %v", all, err)
		}
		memory, err := files.MemoryHere()
		if err != nil {
			t.Fatal(err)
		}
		var full shared.NoRoom
		big := shared.SandboxSize{Memory: memory.TotalMB/1024 - 3, MostMemory: memory.TotalMB / 1024, Disk: 8}
		if err := sandboxes.Start(ctx, shared.Sandbox{Name: "third", Size: big}); !errors.As(err, &full) {
			t.Errorf("a third with %d GB: %v", big.Memory, err)
		}
	})
	t.Run("stops and goes on", func(t *testing.T) {
		if said, err := in("second", "echo kept >note", false); err != nil {
			t.Fatal(said, err)
		}
		if err := errors.Join(sandboxes.Stop(ctx, "second"), sandboxes.Resume(ctx, "second")); err != nil {
			t.Fatal(err)
		}
		if said, err := in("second", "cat note", false); said != "kept" || err != nil {
			t.Errorf("%q, %v", said, err)
		}
	})
	t.Run("talks while it runs", func(t *testing.T) {
		var code shared.ExitCode
		var said bytes.Buffer
		err := sandboxes.Run(ctx, "second", shared.SandboxCommand{Args: []string{"sh", "-c", `read line; echo "$line $MOOD in $PWD"; exit 3`},
			Folder: "/tmp", Env: map[string]string{"MOOD": "glad"}, In: strings.NewReader("hello\n"), Out: &said, Err: &said})
		if said.String() != "hello glad in /tmp\n" || !errors.As(err, &code) || code != 3 {
			t.Errorf("%q, %v", said.String(), err)
		}
	})
	if err := sandboxes.Stop(ctx, "second"); err != nil {
		t.Error(err)
	}
	t.Run("a worker builds an item", func(t *testing.T) { aWorkerInARealSandbox(ctx, t, sandboxes, small) })
	t.Run("a worker has the notes and the skills", func(t *testing.T) { aWorkersNotesInARealSandbox(ctx, t, sandboxes, small) })
	t.Run("a chat", func(t *testing.T) { aChatInARealSandbox(ctx, t, sandboxes, small) })
	t.Run("a sign-in by a link", func(t *testing.T) { aSignInByLink(ctx, t, sandboxes, small) })
	t.Run("a sign-in that ran out", func(t *testing.T) { aSignInThatRunsOut(ctx, t, sandboxes, small) })
	t.Run("a sign-in of a Console account that ran out", func(t *testing.T) { aConsoleSignInThatRunsOut(ctx, t, sandboxes, small) })
	t.Run("a sign-in to Codex by a link", func(t *testing.T) { aSignInToCodexByLink(ctx, t, sandboxes, small) })
	t.Run("Codex works", func(t *testing.T) { codexInARealSandbox(ctx, t, sandboxes, small) })
	t.Run("a free model works", func(t *testing.T) { aFreeModelInARealSandbox(ctx, t, sandboxes, small) })
	t.Run("a project is opened at an address", func(t *testing.T) { aServerInARealSandbox(ctx, t, sandboxes, small) })
	disk, err := maker.Disk()
	if err != nil || disk < 1<<30 || disk > 12<<30 {
		t.Errorf("two sandboxes and their image take %d bytes, %v", disk, err)
	}
	t.Logf("everything takes %.1f GB", float64(disk)/(1<<30))
	if err := sandboxes.Remove(ctx, "first"); err != nil {
		t.Error(err)
	}
}
