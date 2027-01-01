// Package qbs_test checks cli/cmd/qbs by running the real program: built once for the
// run, started in a home of its own, and judged by what it prints, serves and writes.
package qbs_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// version is the release the program built here says it is.
const version = "1.2.3"

const pkg = "github.com/apourman/qbs/cli/cmd/qbs"

// What the run has before any test changes the environment.
var (
	temp, ownHome, userHome, source string
	buildEnv                        []string
	goTool                          string
	usual                           forgejoAddress
	// taken is the usual address of this run's qbs app. Another program has it, so
	// each app takes a port of its own.
	taken string
)

func TestMain(m *testing.M) {
	if marker := os.Getenv("QBS_TEST_GH_HELPER_MARKER"); marker != "" {
		_ = os.WriteFile(marker, []byte("invoked\n"), 0o644)
		os.Exit(99)
	}
	os.Exit(runTests(m))
}

// runTests gives this run a session temp root of its own, so that no qbs clean
// in it reaches the real one, and a home for the tests that set none.
func runTests(m *testing.M) int {
	var err error
	if temp, err = os.MkdirTemp("", "qbs-"); err == nil {
		temp, err = filepath.EvalSymlinks(temp)
	}
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(temp) }()
	ownHome = filepath.Join(temp, "home")
	// A test that wants qbs to run in WSL says so, and stands in for Windows. Otherwise the
	// pages of the others would ask the real one about its window.
	if err := os.Unsetenv("WSL_DISTRO_NAME"); err != nil {
		panic(err)
	}
	userHome, buildEnv = os.Getenv("HOME"), os.Environ()
	if err := errors.Join(os.Mkdir(ownHome, 0o755), os.Setenv("CLAUDE_CODE_TMPDIR", temp)); err != nil {
		panic(err)
	}
	if source, err = os.Getwd(); err == nil {
		goTool, err = exec.LookPath("go")
	}
	if err != nil {
		panic(err)
	}
	usual.listen()
	taken = anotherProgram()
	return m.Run()
}

// forgejoAddress is what this run's qbs takes for the address Forgejo gives itself, so
// that no test reaches a Forgejo on this computer. It answers as the Forgejo of the
// test that runs, and otherwise as no Forgejo at all.
type forgejoAddress struct {
	url     string
	answers atomic.Pointer[http.Handler]
}

func (f *forgejoAddress) listen() {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	f.url = "http://" + listener.Addr().String()
	go func() {
		_ = http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if h := f.answers.Load(); h != nil {
				(*h).ServeHTTP(w, r)
				return
			}
			http.NotFound(w, r)
		}))
	}()
}

// serve answers with h until t ends.
func (f *forgejoAddress) serve(t *testing.T, h http.Handler) string {
	f.answers.Store(&h)
	t.Cleanup(func() { f.answers.Store(nil) })
	return f.url
}

// anotherProgram listens until the run ends, and knows nothing of qbs. It returns where.
func anotherProgram() string {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	go func() { _ = http.Serve(listener, http.NotFoundHandler()) }()
	return listener.Addr().String()
}

// program returns the real qbs, built once for this run.
var program = sync.OnceValues(func() (string, error) { return build(version, usual.url, taken, nil) })

// build builds qbs as release version is built, with forgejo as the address Forgejo gives
// itself and address as the usual one of qbs app. Changed names the file that stands in for each
// of those source files.
//
// The computer of a test may or may not be able to run the Forgejo that comes with qbs, so
// what is built here takes it that it cannot, unless one of flags says otherwise.
func build(version, forgejo, address string, changed map[string]string, flags ...string) (string, error) {
	if err := readSources(); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(temp, "bin-")
	if err != nil {
		return "", err
	}
	replace := map[string]string{}
	maps.Copy(replace, changed)
	if runtime.GOOS == "windows" {
		trust := filepath.Join(dir, "trust.go")
		if err := os.WriteFile(trust, []byte(machine.TrustNamed), 0o644); err != nil {
			return "", err
		}
		replace[filepath.Join(source, "..", "..", "..", "cmd", "qbs", "trust_for_tests.go")] = trust
	}
	list, err := json.Marshal(struct{ Replace map[string]string }{replace})
	if err != nil {
		return "", err
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, list, 0o644); err != nil {
		return "", err
	}
	path := filepath.Join(dir, machine.Exe("qbs"))
	linked := append([]string{"-X main.version=" + version + " -X main.usualForgejo=" + forgejo + " -X main.usualAddress=" + address + " -X main.canRunForgejo=no"}, flags...)
	_, err = goSays("build", "-ldflags", strings.Join(linked, " "), "-overlay", overlay, "-o", path, pkg)
	return path, err
}

func goSays(args ...string) (string, error) {
	cmd := exec.Command(goTool, args...)
	cmd.Dir, cmd.Env = source, buildEnv
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go %s: %w\n%s", args[0], err, said.String())
	}
	return out.String(), nil
}

// readSources opens what qbs is built from. go test keeps a pass until a file the test
// opened changes, and nothing else here reads package main.
func readSources() error {
	list, err := goSays("list", "-deps", "-f", `{{if .Module}}{{if .Module.Main}}{{$dir := .Dir}}{{$dir}}{{"\n"}}{{range .GoFiles}}{{$dir}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}{{$dir}}/{{.}}{{"\n"}}{{end}}{{end}}{{end}}`, pkg)
	if err != nil {
		return err
	}
	for _, path := range strings.Split(strings.TrimSpace(list), "\n") {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		file.Close()
	}
	return nil
}

// environment is the one a test has now, with a home of this run for qbs unless the test
// set one.
func environment() []string {
	env := os.Environ()
	if os.Getenv("HOME") == userHome {
		env = append(env, machine.HomeEnv(ownHome)...)
	}
	// A test of a computer that lacks a program gives qbs a PATH apart from its own.
	if path := os.Getenv("QBS_TEST_PATH"); path != "" {
		env = append(env, "PATH="+path)
	}
	return env
}

// runQbs runs qbs args in dir, or here when dir is "". The error holds what qbs said
// when it failed, and stderr the rest of what it wrote there.
func runQbs(dir string, args []string, input io.Reader, stdout, stderr io.Writer) error {
	path, err := program()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, args...)
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout = dir, environment(), input, stdout
	var said bytes.Buffer
	cmd.Stderr = &said
	err = cmd.Run()
	rest, why := said.String(), ""
	if at := strings.LastIndex("\n"+rest, "\nqbs: "); at >= 0 && err != nil {
		rest, why = rest[:at], strings.TrimSuffix(rest[at+len("qbs: "):], "\n")
		err = errors.New(why)
	}
	if _, problem := io.WriteString(stderr, rest); problem != nil {
		return problem
	}
	return err
}

// app is a qbs that a test started, and that serves qbs's page or has opened it in one
// that runs already.
type app struct {
	T *testing.T
	// Address is where its page is, and Opened the address it printed.
	Address, Opened string
	cmd             *exec.Cmd
	home            string
	ended           bool
}

// Browser is a new one, with no cookies. Like a real one it takes any name that
// ends in .localhost for this computer.
func (a *app) Browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", a.Address)
	}}}
}

// Get returns the status, text and final address of path in b.
func (a *app) Get(b *http.Client, path string) (int, string, string) {
	a.T.Helper()
	if strings.HasPrefix(path, "/") {
		path = "http://qbs.localhost:" + a.port() + path
	}
	req, err := http.NewRequest("GET", path, nil)
	if err != nil {
		a.T.Fatal(err)
	}
	req.Header.Set("Accept", "text/html,*/*")
	res, err := b.Do(req)
	if err != nil {
		a.T.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body), res.Request.URL.String()
}

// startQbs runs qbs args in dir, built by bin, and returns it once it has printed the
// given number of lines, with what they say. They name the address of the page.
func startQbs(bin func() (string, error), dir string, lines int, args ...string) (*app, string, error) {
	path, err := bin()
	if err != nil {
		return nil, "", err
	}
	cmd := exec.Command(path, args...)
	cmd.Dir, cmd.Env = dir, environment()
	var warned bytes.Buffer
	cmd.Stderr, cmd.WaitDelay = &warned, time.Second
	if root := os.Getenv("QBS_DEBUG_HANG"); root != "" { // [DEBUG-hang]
		if f, err := os.CreateTemp(root, fmt.Sprintf("stderr-%d-*.txt", os.Getpid())); err == nil {
			cmd.Stderr = io.MultiWriter(&warned, f)
			cmd.Env = append(cmd.Env, "GOTRACEBACK=all")
		}
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	if err := cmd.Start(); err != nil {
		return nil, "", err
	}
	a := &app{cmd: cmd}
	for _, entry := range cmd.Env {
		if home, ok := strings.CutPrefix(entry, "HOME="); ok {
			a.home = home
		}
	}
	read := bufio.NewReader(out)
	said := ""
	for range lines {
		line, err := read.ReadString('\n')
		said += line
		if err != nil {
			a.kill()
			return nil, "", fmt.Errorf("qbs %s said %q and %q", args[0], said, warned.String())
		}
	}
	go func() { _, _ = io.Copy(io.Discard, read) }()
	a.Opened = regexp.MustCompile(`http://\S+`).FindString(said)
	at, err := url.Parse(a.Opened)
	if err != nil || at.Port() == "" {
		a.kill()
		return nil, "", fmt.Errorf("no address in %q and %q", said, warned.String())
	}
	a.Address = net.JoinHostPort("127.0.0.1", at.Port())
	return a, said, nil
}

// startServing runs qbs app for folder, built by bin, and when the test ends asks it
// to stop, unless it did before.
func startServing(t *testing.T, bin func() (string, error), folder string) *app {
	t.Helper()
	a, _, err := startQbs(bin, folder, 1, "app", folder)
	if err != nil {
		t.Fatal(err)
	}
	a.T = t
	t.Cleanup(func() {
		if !a.ended {
			a.stop(t)
		}
	})
	return a
}

func (a *app) port() string {
	_, port, _ := net.SplitHostPort(a.Address)
	return port
}

// key is the one the app keeps in its home.
func (a *app) key() (overview.Key, error) {
	return overviewfiles.Key(filepath.Join(a.home, ".config", "qbs", "app-key"))
}

func (a *app) kill() {
	a.ended = true
	killAll(a.cmd)
	_ = a.cmd.Wait()
}

// killAll ends cmd, and on Windows what it started too: after an update the qbs that serves
// is another process there.
func killAll(cmd *exec.Cmd) {
	if runtime.GOOS == "windows" {
		_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	}
	_ = cmd.Process.Kill()
}

// stop asks the app to end, as a newer qbs does, and wants it to end well.
func (a *app) stop(t *testing.T) {
	t.Helper()
	a.stopWith(t, a.key)
}

// stopWith is stop with the key that key returns.
func (a *app) stopWith(t *testing.T, key func() (overview.Key, error)) {
	t.Helper()
	if err := (overviewfiles.Instances{Key: key}).Stop(a.port()); err != nil {
		t.Error("stop:", err)
		a.kill()
		return
	}
	a.ends(t)
}

// ends waits for qbs to end, and wants it to end well.
func (a *app) ends(t *testing.T) {
	t.Helper()
	a.ended = true
	ended := make(chan error, 1)
	go func() { ended <- a.cmd.Wait() }()
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(machine.Patience):
		t.Error("qbs is still running")
		_ = a.cmd.Process.Kill()
		<-ended
	}
}

// pass opens the address the app printed, as a browser does, and returns what lets that
// browser in from then on.
func (a *app) pass() (*http.Cookie, error) { return a.passFor(a.Opened) }

func (a *app) passFor(address string) (*http.Cookie, error) {
	client := &http.Client{
		Timeout:       machine.Patience,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{DisableKeepAlives: true},
	}
	req, err := http.NewRequest("GET", strings.Replace(address, "//qbs.localhost:", "//127.0.0.1:", 1), nil)
	if err != nil {
		return nil, err
	}
	req.Host = "qbs.localhost:" + a.port()
	req.Header.Set("Accept", "text/html")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	res.Body.Close()
	if len(res.Cookies()) != 1 {
		return nil, fmt.Errorf("opening %s = %d with no pass", address, res.StatusCode)
	}
	return res.Cookies()[0], nil
}

// letIn opens the address the app printed, and returns its pages as that browser gets them.
// A ticket that a page then opens gets the browser a new pass, as after a restart.
func (a *app) letIn() (http.Handler, error) {
	first, err := a.pass()
	if err != nil {
		return nil, err
	}
	var pass atomic.Pointer[http.Cookie]
	pass.Store(first)
	pages := &httputil.ReverseProxy{
		Transport: artifactPages{},
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Scheme, r.Out.URL.Host, r.Out.Host = "http", a.Address, r.In.Host
			r.Out.AddCookie(pass.Load())
		},
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0), // a test that gives up on an answer
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if !query.Has("ticket") {
			// An answer that comes line by line may begin before all of the question has gone on to
			// qbs. The server closes the rest of it then, and the proxy drops the answer.
			_ = http.NewResponseController(w).EnableFullDuplex()
			pages.ServeHTTP(w, r)
			return
		}
		next, err := a.passFor("http://qbs.localhost:" + a.port() + r.URL.String())
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		pass.Store(next)
		query.Del("ticket")
		http.Redirect(w, r, r.URL.Path+"?"+query.Encode(), http.StatusSeeOther)
	}), nil
}

// artifactPages goes where the app sends a browser for an artifact's page, which has
// an origin of its own there, as a browser does.
type artifactPages struct{}

func (artifactPages) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil || r.Method != http.MethodGet || !strings.HasPrefix(res.Header.Get("Location"), "/open/") {
		return res, err
	}
	res.Body.Close()
	to, err := res.Location()
	if err != nil {
		return nil, err
	}
	again := r.Clone(r.Context())
	again.URL = to
	return http.DefaultTransport.RoundTrip(again)
}

// page is the page qbs app serves for folder, as a browser it let in gets it. The app
// starts with the first request, and again when the environment has changed since, as a
// program reads that when it starts.
func page(t *testing.T, bin func() (string, error), folder string) http.Handler {
	var (
		mu      sync.Mutex
		running *app
		// key is what running let in with: a test may change the home since, the key in it too.
		key overview.Key
		env []string
		way http.Handler
	)
	// It is asked to stop, not killed: the Git that it runs would write on while the test
	// removes its home.
	stop := func() {
		if running != nil {
			running.stopWith(t, func() (overview.Key, error) { return key, nil })
			running = nil
		}
	}
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		stop()
	})
	start := func() error {
		mu.Lock()
		defer mu.Unlock()
		if running != nil && slices.Equal(env, environment()) {
			return nil
		}
		stop()
		a, _, err := startQbs(bin, folder, 1, "app", folder)
		if err != nil {
			return err
		}
		running, env = a, environment()
		if way, err = a.letIn(); err != nil {
			return err
		}
		key, err = a.key()
		return err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := start(); err != nil {
			t.Error(err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		mu.Lock()
		h := way
		mu.Unlock()
		h.ServeHTTP(w, r)
	})
}
