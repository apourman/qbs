package tests

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	forgejofiles "github.com/apourman/qbs/core/forgejo/data"
	forgejo "github.com/apourman/qbs/core/forgejo/usecases"
	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	sandboxfiles "github.com/apourman/qbs/core/sandboxes/data"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// connection is what qbs is connected to.
type connection struct{ address string }

func (c *connection) ConnectedAddress() string { return c.address }

// TestARealForgejo sets up the Forgejo that comes with qbs in a folder of its own, uses it and
// ends its sandbox the hard way. It downloads about 190 MB and takes 1 GB of memory, so it runs
// only when asked to, as .github/workflows/sandbox.yml does.
func TestARealForgejo(t *testing.T) {
	if os.Getenv("QBS_TEST_SANDBOXES") == "" {
		t.Skip("no real sandbox is started; set QBS_TEST_SANDBOXES=1 on a computer that can run them")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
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
	})
	if err := maker.Fetch(ctx, func(int) {}); err != nil {
		t.Fatal(err)
	}
	// Forgejo has an image of its own, so the one with the agents is not made here.
	if err := made.Use(files.InUse{Program: "program-" + sandboxfiles.Version, Image: "none"}); err != nil {
		t.Fatal(err)
	}
	sandboxes := &files.Counted{Sandboxes: made, Memory: files.MemoryHere}
	dir := filepath.Join(t.TempDir(), "forgejo")
	// Two that share a folder are two qbs that run at once.
	server, other := &forgejofiles.Server{Sandboxes: sandboxes, Dir: dir}, &forgejofiles.Server{Sandboxes: sandboxes, Dir: dir}
	to := &connection{}
	timed := func(what string, do func() error) {
		t.Helper()
		began := time.Now()
		if err := do(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		t.Logf("%s took %.1f s", what, time.Since(began).Seconds())
	}

	var login forgejo.SetUpForgejoOutput
	timed("setting it up", func() (err error) {
		login, err = forgejo.NewSetUpForgejoUseCase(server, to).Execute(ctx, forgejo.SetUpForgejoInput{})
		return err
	})
	if login.Refusal != "" {
		t.Fatal(login.Refusal)
	}
	to.address = login.Address
	keep := forgejo.NewKeepForgejoUseCase(server, to)

	// call returns what the API says to whoever sign signs in.
	call := func(sign func(*http.Request), method, path string, body any) (int, map[string]any) {
		data, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, method, login.Address+"/api/v1"+path, bytes.NewReader(data))
		if err != nil {
			t.Error(err)
			return 0, nil
		}
		req.Header.Set("Content-Type", "application/json")
		sign(req)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, nil // it is being ended
		}
		defer resp.Body.Close()
		var said map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&said)
		return resp.StatusCode, said
	}
	key := func(req *http.Request) { req.Header.Set("Authorization", "token "+login.Key) }
	as := func(password string) func(*http.Request) {
		return func(req *http.Request) { req.SetBasicAuth("me", password) }
	}
	repository := func(name string) bool {
		status, _ := call(key, "POST", "/user/repos", map[string]any{"name": name, "private": true, "auto_init": true, "default_branch": "main"})
		return status == http.StatusCreated
	}

	t.Run("lets in only this computer, and nobody without the account", func(t *testing.T) {
		if status, said := call(key, "GET", "/user", nil); status != http.StatusOK || said["login"] != "me" {
			t.Errorf("the key: %d, %v", status, said)
		}
		if status, _ := call(func(*http.Request) {}, "GET", "/repos/search", nil); status != http.StatusForbidden {
			t.Errorf("without an account: %d", status)
		}
		_, port, _ := net.SplitHostPort(strings.TrimPrefix(login.Address, "http://"))
		addresses, err := net.InterfaceAddrs()
		if err != nil {
			t.Fatal(err)
		}
		for _, address := range addresses {
			ip := address.(*net.IPNet).IP
			if ip.IsLoopback() {
				continue
			}
			if conn, err := (&net.Dialer{Timeout: time.Second}).Dial("tcp", net.JoinHostPort(ip.String(), port)); err == nil {
				conn.Close()
				t.Errorf("it can be reached at %s", ip)
			}
		}
	})
	t.Run("tells its password and takes another", func(t *testing.T) {
		read, change := forgejo.NewReadForgejoPasswordUseCase(server), forgejo.NewChangeForgejoPasswordUseCase(server)
		first, err := read.Execute(ctx)
		if status, _ := call(as(first.Password), "GET", "/user", nil); err != nil || first.Changed || first.User != "me" || status != http.StatusOK {
			t.Fatalf("the first one: %d, %+v, %v", status, first, err)
		}
		const next = `one's "own" $password`
		if refusal, err := change.Execute(ctx, next); refusal != "" || err != nil {
			t.Fatal(refusal, err)
		}
		if now, err := read.Execute(ctx); now.Password != next || now.Changed || err != nil {
			t.Errorf("after the change: %+v, %v", now, err)
		}
		old, _ := call(as(first.Password), "GET", "/user", nil)
		if now, _ := call(as(next), "GET", "/user", nil); old != http.StatusUnauthorized || now != http.StatusOK {
			t.Errorf("signing in with the old one: %d, and with the new one: %d", old, now)
		}
		// As a person does it in Forgejo.
		if status, said := call(as(next), "PATCH", "/admin/users/me", map[string]any{"login_name": "me", "source_id": 0, "password": "changed elsewhere"}); status != http.StatusOK {
			t.Fatal(status, said)
		}
		if now, err := read.Execute(ctx); !now.Changed || err != nil {
			t.Errorf("after a change in Forgejo: %+v, %v", now, err)
		}
		if refusal, err := change.Execute(ctx, next); refusal != "" || err != nil {
			t.Error("without knowing the one that counts:", refusal, err)
		}
	})
	t.Run("loses nothing when it is ended hard", func(t *testing.T) {
		var mu sync.Mutex
		var kept []string
		for round := range 3 {
			ended := make(chan struct{})
			var writers sync.WaitGroup
			for writer := range 2 {
				writers.Go(func() {
					for i := 0; ; i++ {
						select {
						case <-ended:
							return
						default:
						}
						if name := fmt.Sprintf("r%d-%d-%d", round, writer, i); repository(name) {
							mu.Lock()
							kept = append(kept, name)
							mu.Unlock()
						}
					}
				})
			}
			time.Sleep(2500 * time.Millisecond)
			if round == 0 { // the command that makes one has to wait for the database
				if _, err := server.Key(ctx); err != nil {
					t.Error("a key while it is busy:", err)
				}
			}
			endHard(t, made.Dir)
			close(ended)
			writers.Wait()
			timed("coming back", func() error { return keep.Execute(ctx) })
		}
		if len(kept) < 3 {
			t.Errorf("only %d repositories were made", len(kept))
		}
		for _, name := range kept {
			if status, _ := call(key, "GET", "/repos/me/"+name+"/branches/main", nil); status != http.StatusOK {
				t.Errorf("%s was made and is gone: %d", name, status)
			}
		}
		var said bytes.Buffer
		script := `cd /var/lib/gitea/git/repositories/me; for r in "$@"; do git -C "$r.git" fsck --strict 2>&1 | grep -v ^notice | sed "s/^/$r: /"; done; true`
		if err := sandboxes.Run(ctx, "forgejo", shared.SandboxCommand{Args: append([]string{"sh", "-c", script, "sh"}, kept...), Out: &said, Err: &said}); err != nil || said.Len() > 0 {
			t.Errorf("Git finds in what was saved: %s, %v", said.String(), err)
		}
		t.Logf("%d repositories, and all are whole", len(kept))
	})
	t.Run("takes a push", func(t *testing.T) {
		if status, said := call(key, "POST", "/user/repos", map[string]any{"name": "large", "private": true}); status != http.StatusCreated {
			t.Fatal(status, said)
		}
		code := t.TempDir()
		large := make([]byte, 40<<20)
		_, _ = rand.Read(large) // it never fails
		if err := os.WriteFile(filepath.Join(code, "large"), large, 0o600); err != nil {
			t.Fatal(err)
		}
		timed("40 MB", func() error {
			for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.name=me", "-c", "user.email=me@example.com", "commit", "-qm", "large"},
				{"push", "-q", login.Address + "/me/large.git", "main"}} {
				cmd := exec.CommandContext(ctx, "git", args...)
				cmd.Dir = code
				cmd.Env = append(os.Environ(), "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: token "+login.Key)
				if out, err := cmd.CombinedOutput(); err != nil {
					return fmt.Errorf("git %s: %w %s", args[0], err, out)
				}
			}
			return nil
		})
	})
	t.Run("takes the large files of a project and gives them back", func(t *testing.T) {
		timed("60 MB there and back", func() error { savesLargeFiles(t, login.Address, login.Key); return nil })
	})
	t.Run("ends with the last qbs, and has everything after", func(t *testing.T) {
		if err := forgejo.NewKeepForgejoUseCase(other, to).Execute(ctx); err != nil {
			t.Fatal("the second qbs:", err)
		}
		show := forgejo.NewShowForgejoUseCase(server, to)
		shown, err := show.Execute(ctx)
		if err != nil || !shown.Running || !shown.Connected || shown.Use.MemoryMB < 50 || shown.Use.MemoryMB > 1024 || shown.Use.MostMemoryMB != 1024 || shown.Use.Disk < 40<<20 || shown.Use.Disk > 1<<30 {
			t.Errorf("it is %+v, %v", shown, err)
		}
		t.Logf("it uses %d MB of memory and %d MB of disk", shown.Use.MemoryMB, shown.Use.Disk>>20)
		if err := forgejo.NewLeaveForgejoUseCase(other).Execute(ctx); err != nil || !server.Answers(ctx) {
			t.Errorf("it ended while a qbs used it: %v", err)
		}
		timed("ending", func() error { return forgejo.NewLeaveForgejoUseCase(server).Execute(ctx) })
		if all, err := sandboxes.List(ctx); len(all) != 0 || err != nil {
			t.Errorf("left are %v, %v", all, err)
		}
		if shown, err := show.Execute(ctx); shown.Running || shown.Use.MemoryMB != 0 || err != nil {
			t.Errorf("after the end it is %+v, %v", shown, err)
		}
		timed("starting again", func() error { return keep.Execute(ctx) })
		if status, _ := call(key, "GET", "/repos/me/large/branches/main", nil); status != http.StatusOK {
			t.Errorf("the push is gone: %d", status)
		}
	})
	t.Run("rests while the user has another, and goes on after", func(t *testing.T) {
		to.address = "https://git.example.com"
		if err := forgejo.NewRestForgejoUseCase(server, to).Execute(ctx); err != nil || server.Answers(ctx) {
			t.Fatal("it still runs:", err)
		}
		if again, err := forgejo.NewSetUpForgejoUseCase(server, to).Execute(ctx, forgejo.SetUpForgejoInput{}); again.Refusal == "" || err != nil {
			t.Errorf("a second one beside the user's own: %+v, %v", again, err)
		}
		to.address = ""
		again, err := forgejo.NewSetUpForgejoUseCase(server, to).Execute(ctx, forgejo.SetUpForgejoInput{})
		if err != nil || again.Address != login.Address || again.Key == login.Key {
			t.Fatalf("going back to it: %+v, %v", again, err)
		}
		login = again
		if status, _ := call(key, "GET", "/repos/me/large", nil); status != http.StatusOK {
			t.Errorf("what was saved is gone: %d", status)
		}
	})
	t.Run("never makes an empty one in place of what is lost", func(t *testing.T) {
		if err := server.Stop(ctx); err != nil {
			t.Fatal(err)
		}
		lost := filepath.Join(dir, "data", "disk.raw")
		if err := os.Rename(lost, lost+".away"); err != nil {
			t.Fatal(err)
		}
		if err := server.Start(ctx); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("without its disk: %v", err)
		}
		if _, err := os.Stat(lost); err == nil {
			t.Error("there is an empty disk now")
		}
	})
	t.Run("updates an older one and goes back when that fails", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "forgejo")
		before := forgejofiles.Release{Version: "11.0.16", Image: "codeberg.org/forgejo/forgejo@sha256:f7c2234b9ef3115c00f0b6dc6d2d0923171ab7785995f83ca70fb132b81b79e0"}
		to.address = ""
		var err error
		old := &forgejofiles.Server{Sandboxes: sandboxes, Dir: dir, Newest: before}
		if login, err = forgejo.NewSetUpForgejoUseCase(old, to).Execute(ctx, forgejo.SetUpForgejoInput{}); err != nil {
			t.Fatal(err)
		}
		if !repository("kept") {
			t.Fatal("no repository was made")
		}
		is := func(when, version string) {
			t.Helper()
			if status, said := call(key, "GET", "/version", nil); status != http.StatusOK || !strings.HasPrefix(fmt.Sprint(said["version"]), version+"+") {
				t.Errorf("%s it is %d, %v", when, status, said)
			}
			if status, _ := call(key, "GET", "/repos/me/kept/branches/main", nil); status != http.StatusOK {
				t.Errorf("%s what was saved is gone: %d", when, status)
			}
		}
		is("before", before.Version)
		if err := old.Stop(ctx); err != nil {
			t.Fatal(err)
		}
		now := &forgejofiles.Server{Sandboxes: sandboxes, Dir: dir}
		timed("updating", func() error { return now.Start(ctx) })
		is("after the update", forgejofiles.Version)
		if err := now.Stop(ctx); err != nil {
			t.Fatal(err)
		}
		// An older Forgejo refuses the disk of a newer one.
		broken := &forgejofiles.Server{Sandboxes: sandboxes, Dir: dir, Newest: forgejofiles.Release{Version: "99.0.0", Image: before.Image}}
		timed("an update that fails", func() error { return broken.Start(ctx) })
		is("after an update that failed", forgejofiles.Version)
		if shown, err := broken.Release(); shown.Held == nil || shown.Version != forgejofiles.Version || err != nil {
			t.Errorf("it is %+v, %v", shown, err)
		} else {
			t.Log("it says:", shown.Held.Why)
		}
		if err := broken.Stop(ctx); err != nil {
			t.Fatal(err)
		}
	})
}

// savesLargeFiles has qbs save a project in the real Forgejo at address, to which key opens, and bring it
// back as on another computer. The user's own Git LFS then gets its large file, as qbs says.
func savesLargeFiles(t *testing.T, address, key string) {
	t.Helper()
	home := t.TempDir()
	machine.Home(t, home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for name, value := range map[string]string{"user.name": "me", "user.email": "me@example.com", "forgejo.url": address} {
		machine.Git(t, home, "config", "--global", name, value)
	}
	token := filepath.Join(home, "token")
	if err := errors.Join(os.WriteFile(token, []byte(key), 0o600), os.MkdirAll(filepath.Join(home, "back"), 0o755)); err != nil {
		t.Fatal(err)
	}
	// It answers Git as qbs git-credential does.
	program := machine.Script(t, filepath.Join(home, "qbs"), "#!/bin/sh\n[ \"$*\" != 'git-credential get' ] || printf 'username=me\\npassword="+key+"\\n'\n")
	ours := projectfiles.Forgejo{TokenFile: token, Program: program, WithoutSSH: func(at string) bool { return at == address }}

	large := make([]byte, 60<<20)
	_, _ = rand.Read(large) // it never fails
	sum := fmt.Sprintf("%x", sha256.Sum256(large))
	dir := filepath.Join(home, "fleet")
	machine.Git(t, home, "init", "-q", "-b", "main", dir)
	stored := filepath.Join(dir, ".git", "lfs", "objects", sum[:2], sum[2:4], sum)
	if err := errors.Join(os.MkdirAll(filepath.Dir(stored), 0o755), os.WriteFile(stored, large, 0o600),
		os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.png filter=lfs diff=lfs merge=lfs -text\n"), 0o600),
		os.WriteFile(filepath.Join(dir, "ship.png"), []byte(fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", sum, len(large))), 0o600)); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, dir, "add", ".")
	machine.Git(t, dir, "commit", "-qm", "A ship")
	saved, err := making.NewSaveProjectUseCase(projectfiles.Checkout{}, ours, &projectfiles.Reports{}).Execute(making.SaveProjectInput{Dir: dir})
	if err != nil || saved.Refusal != "" || saved.Left != (projects.LargeLeft{All: 1}) {
		t.Fatalf("saving it: %+v, %v", saved, err)
	}
	if left, err := ours.Left(dir, saved.Repository); err != nil || left != (projects.LargeLeft{All: 1}) {
		t.Errorf("then Forgejo lacks %+v, %v", left, err)
	}
	startsAWorker(t, home, dir, key, saved.Repository, ours)

	back := func(name string) (dir string, small int) {
		t.Helper()
		bring := making.NewBringCodeUseCase(projectfiles.CodeServers{Forgejo: ours}, projectfiles.Copies{Folder: filepath.Join(home, "back")})
		brought, err := bring.Execute(making.BringCodeInput{Source: projects.Source{Address: saved.Repository.Address}, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return brought.Dir, brought.Small
	}
	whole := func(dir string) {
		t.Helper()
		if got, err := os.ReadFile(filepath.Join(dir, "ship.png")); err != nil || !bytes.Equal(got, large) {
			t.Errorf("the large file came back with %d bytes, %v", len(got), err)
		}
	}
	first, small := back("without")
	if small != 1 {
		t.Errorf("without Git LFS it says that %d large files are small", small)
	}
	if exec.Command("git", "lfs", "version").Run() != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("there is no Git LFS to get the file back with")
		}
		t.Skip("no Git LFS here to get the file back with")
	}
	machine.Git(t, home, "lfs", "install")
	machine.Git(t, first, "lfs", "pull")
	whole(first)
	second, small := back("with")
	if small != 0 {
		t.Errorf("with Git LFS it says that %d large files are small", small)
	}
	whole(second)
}

// endHard ends each machine of the sandboxes in dir as a crash of the computer would.
func endHard(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		script := fmt.Sprintf(`Get-Process msb | Where-Object { $_.Path -like '%s\*' } | Stop-Process -Force`, dir)
		if out, err := exec.Command("powershell", "-NoProfile", "-Command", script).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return
	}
	ended := 0
	all, _ := filepath.Glob("/proc/[0-9]*/exe")
	for _, exe := range all {
		if path, err := os.Readlink(exe); err != nil || !strings.HasPrefix(path, dir+"/") {
			continue
		}
		var pid int
		if _, err := fmt.Sscanf(exe, "/proc/%d/exe", &pid); err != nil {
			t.Fatal(err)
		}
		if process, err := os.FindProcess(pid); err == nil && process.Kill() == nil {
			ended++
		}
	}
	if ended == 0 {
		t.Fatal("no machine was running")
	}
}

// startsAWorker has a worker start in a project that has only a part of its files, from what is newest in
// the real Forgejo. dir has the same project with all of them.
func startsAWorker(t *testing.T, home, dir, key string, of projects.Repository, ours projectfiles.Forgejo) {
	t.Helper()
	part := filepath.Join(home, "part")
	machine.Git(t, home, "clone", "-q", "--no-checkout", "--filter=blob:none", strings.Replace(of.Address, "://", "://me:"+key+"@", 1), part)
	machine.Git(t, part, "remote", "set-url", "origin", of.Address)
	if lacks := machine.Git(t, part, "rev-list", "--objects", "--all", "--missing=print"); !strings.Contains(lacks, "?") {
		t.Errorf("it lacks nothing:\n%s", lacks)
	}
	if left, err := ours.Left(part, of); err != nil || left != (projects.LargeLeft{All: 1}) {
		t.Errorf("for a part of it Forgejo lacks %+v, %v", left, err)
	}
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "A newer one")
	if _, err := ours.Send(dir, of, []string{"main"}, projects.ReachedTags, func(projects.Sending) bool { return true }); err != nil {
		t.Fatal(err)
	}
	code, project := &lanefiles.Code{Folder: &lanefiles.Folder{Dir: filepath.Join(home, "lanes")}, Server: ours}, lanes.Project{Name: "part", Code: part}
	start, refusal, err := code.Newest(t.Context(), project)
	if want := strings.TrimSpace(machine.Git(t, dir, "rev-parse", "main")); err != nil || refusal != "" || start.Behind != "" || start.Commit != want {
		t.Fatalf("it starts from %+v, %q, %v, and not from %s", start, refusal, err, want)
	}
	var bundle bytes.Buffer
	if err := code.Pack(t.Context(), project, start.Commit, &bundle); err != nil || bundle.Len() == 0 {
		t.Errorf("its worker gets %d bytes, %v", bundle.Len(), err)
	}
}
