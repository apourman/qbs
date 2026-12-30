package qbs_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// The tests here hold qbs app --address to contracts/app-address.md.

type addressLine struct{ Address, Started, Problem string }

// fitsContract checks that text is a line of the contract, and returns what it says.
func fitsContract(t *testing.T, text string) addressLine {
	t.Helper()
	var said map[string]any
	if strings.Count(text, "\n") != 1 || !strings.HasSuffix(text, "\n") || json.Unmarshal([]byte(text), &said) != nil {
		t.Fatalf("not one line of JSON: %q", text)
	}
	if fields := slices.Sorted(maps.Keys(said)); !slices.Equal(fields, []string{"address", "contract", "problem", "started"}) || said["contract"] != 1.0 {
		t.Fatalf("not the contract's fields: %s", text)
	}
	var line addressLine
	if err := json.Unmarshal([]byte(text), &line); err != nil {
		t.Fatalf("%v in %s", err, text)
	}
	if at, err := url.Parse(line.Address); err != nil || at.Scheme != "http" || at.Hostname() != "qbs.localhost" || at.Port() == "" || !at.Query().Has("ticket") {
		t.Fatalf("address %q", line.Address)
	}
	if _, err := time.Parse(time.RFC3339Nano, line.Started); err != nil || !strings.HasSuffix(line.Started, "Z") {
		t.Fatalf("started %q is no time in UTC", line.Started)
	}
	return line
}

// standInWSL makes wslinfo say that the networking mode is mode.
func standInWSL(t *testing.T, mode string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no wslinfo: this is what qbs does in WSL")
	}
	bin := t.TempDir()
	machine.Program(t, bin, "wslinfo", "", "echo "+mode)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// asking runs cmd, which asks for an address that no qbs answers yet, and returns its
// line, and the qbs that it became. stop asks that one to end, as the end of the test
// does, and wants it to have printed nothing more.
func asking(t *testing.T, cmd *exec.Cmd) (a *app, line addressLine, stop func()) {
	t.Helper()
	var warned bytes.Buffer
	cmd.Env, cmd.Stderr, cmd.WaitDelay = environment(), &warned, time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	a = &app{T: t, cmd: cmd, home: os.Getenv("HOME")}
	read := bufio.NewReader(out)
	text, err := read.ReadString('\n')
	if err != nil {
		a.kill()
		t.Fatalf("qbs said %q and %q", text, warned.String())
	}
	line = fitsContract(t, text)
	at, _ := url.Parse(line.Address)
	a.Address, a.Opened = net.JoinHostPort("127.0.0.1", at.Port()), line.Address
	stop = func() {
		if a.ended {
			return
		}
		if err := (overviewfiles.Instances{Key: a.key}).Stop(a.port()); err != nil {
			a.kill()
			t.Fatal("stop: ", err)
		}
		if rest, err := io.ReadAll(read); err != nil || len(rest) > 0 {
			t.Errorf("after the line, qbs printed %q, %v", rest, err)
		}
		a.ends(t)
	}
	t.Cleanup(stop)
	return a, line, stop
}

// askingAgain runs qbs app --address for a folder that a qbs serves already, so it has
// to end by itself.
func askingAgain(t *testing.T, folder string) addressLine {
	t.Helper()
	path, err := program()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "app", "--address", folder)
	var said, warned bytes.Buffer
	cmd.Env, cmd.Stdout, cmd.Stderr = environment(), &said, &warned
	if err := cmd.Run(); err != nil {
		t.Fatalf("a second start: %v, %q and %q", err, said.String(), warned.String())
	}
	return fitsContract(t, said.String())
}

func addressCommand(t *testing.T, folder string) *exec.Cmd {
	t.Helper()
	path, err := program()
	if err != nil {
		t.Fatal(err)
	}
	return exec.Command(path, "app", "--address", folder)
}

func TestAppAddressGivesAProgramAWayIntoTheOneQbs(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	machine.Home(t, t.TempDir())
	standInWSL(t, "nat")

	first, line, stop := asking(t, addressCommand(t, folder))
	again := askingAgain(t, folder)
	if line.Problem != "" || again.Problem != "" {
		t.Errorf("problems %q and %q", line.Problem, again.Problem)
	}
	if again.Started != line.Started || again.Address == line.Address {
		t.Errorf("one qbs was %+v and then %+v", line, again)
	}
	if at, _ := url.Parse(again.Address); at.Port() != first.port() {
		t.Errorf("the second address is on port %s, not %s", at.Port(), first.port())
	}
	for _, address := range []string{line.Address, again.Address} {
		if status, body, _ := first.Get(first.Browser(), address); status != 200 || !strings.Contains(body, "<title>qbs</title>") {
			t.Errorf("%s = %d", address, status)
		}
		if status, _, _ := first.Get(first.Browser(), address); status != 403 {
			t.Errorf("%s let in a second browser: %d", address, status)
		}
	}

	stop()
	if _, next, _ := asking(t, addressCommand(t, folder)); next.Started == line.Started {
		t.Errorf("after a restart it still says it started %s", next.Started)
	}
}

func TestAppAddressSaysWhyAWindowsWindowStaysEmpty(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	machine.Home(t, t.TempDir())
	standInWSL(t, "consomme")

	_, line, _ := asking(t, addressCommand(t, folder))
	// The sentence that qbs app prints.
	const why = "Browsers in Windows cannot connect under WSL's consomme networking: set networkingMode=mirrored in .wslconfig (Windows 11 22H2 or later), then restart WSL."
	if line.Problem != why {
		t.Errorf("problem %q", line.Problem)
	}
	if again := askingAgain(t, folder); again.Problem == "" {
		t.Error("a qbs that runs already comes without the problem")
	}
}

func TestAppAddressPrintsNoLineWhenQbsCannotStart(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	home := t.TempDir()
	machine.Home(t, home)
	// A file where its settings go, so it cannot keep its key.
	if err := os.WriteFile(filepath.Join(home, ".config"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for where, why := range map[string]string{folder: "keep others on this computer out", filepath.Join(folder, "gone"): "gone"} {
		var said, warned bytes.Buffer
		err := runQbs(folder, []string{"app", "--address", where}, nil, &said, &warned)
		if err == nil || !strings.Contains(err.Error(), why) || said.Len() > 0 {
			t.Errorf("for %s: %v, and it printed %q", where, err, said.String())
		}
	}
}

func TestAppAddressGoesOnWhenItsAskerIsGoneBeforeTheLine(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Windows has no SIGPIPE")
	}
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	home := t.TempDir()
	machine.Home(t, home)
	standInWSL(t, "nat")
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := addressCommand(t, folder)
	cmd.Env, cmd.Stdout = environment(), write
	// Nothing reads what it writes.
	if err := errors.Join(read.Close(), cmd.Start(), write.Close()); err != nil {
		t.Fatal(err)
	}
	a := &app{T: t, cmd: cmd, home: home}
	t.Cleanup(func() {
		if !a.ended {
			a.kill()
		}
	})
	// It records its port, in a file named by 64 characters, before it writes the line,
	// and another start waits until then.
	record := filepath.Join(home, ".config", "qbs", "apps", strings.Repeat("?", 64))
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if found, _ := filepath.Glob(record); len(found) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("qbs recorded no port")
		}
	}
	at, _ := url.Parse(askingAgain(t, folder).Address)
	a.Address = net.JoinHostPort("127.0.0.1", at.Port())
	a.stop(t)
}

// The Windows window ends once it is closed, and with it what qbs's output leads to.
func TestAppAddressOutlivesTheProgramThatAsked(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Windows has no ulimit and no SIGPIPE")
	}
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	machine.Home(t, t.TempDir())
	standInWSL(t, "nat")
	path, err := program()
	if err != nil {
		t.Fatal(err)
	}
	// It may have only a few files open, so that a test can make it complain.
	cmd := exec.Command("sh", "-c", `ulimit -n 12 && exec "$0" app --address "$1"`, path, folder)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	warned, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = environment()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	a := &app{T: t, cmd: cmd, home: os.Getenv("HOME")}
	text, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		a.kill()
		t.Fatalf("qbs said %q", text)
	}
	at, _ := url.Parse(fitsContract(t, text).Address)
	a.Address = net.JoinHostPort("127.0.0.1", at.Port())
	if err := errors.Join(out.Close(), warned.Close()); err != nil {
		t.Fatal(err)
	}

	// More connections than it may have files open, at both of its addresses, make it
	// write that it cannot take them.
	var held []net.Conn
	reached := map[string]bool{}
	for range 100 {
		for _, host := range []string{"127.0.0.1", "::1"} {
			// One may be refused or time out, and enough others get through.
			if conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, at.Port()), 100*time.Millisecond); err == nil {
				held = append(held, conn)
				reached[host] = true
			}
		}
	}
	time.Sleep(500 * time.Millisecond)
	for _, conn := range held {
		_ = conn.Close()
	}

	// Until it has let go of them all, it has no file free to see whose a new connection is,
	// and hangs up. That takes under a second, and a computer with much to do far longer.
	const patience = 30 * time.Second
	client := http.Client{Timeout: patience, Transport: &http.Transport{DisableKeepAlives: true}}
	for host := range reached {
		for end := time.Now().Add(patience); ; time.Sleep(50 * time.Millisecond) {
			res, err := client.Get("http://" + net.JoinHostPort(host, at.Port()))
			if err == nil {
				res.Body.Close()
				break
			}
			if time.Now().After(end) {
				a.kill()
				t.Fatal("it does not answer any more:", err)
			}
		}
	}
	a.stop(t)
}
