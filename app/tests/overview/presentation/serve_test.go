package presentation_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apourman/qbs/app/overview/presentation"
	overview "github.com/apourman/qbs/core/overview/domain"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// replaced is a qbs with a Forgejo, whose place another qbs takes.
type replaced struct {
	// looks counts the looks at Forgejo, of which one runs until it is given up.
	looks, running atomic.Int32
	mu             sync.Mutex
	did            []string
	started        chan struct{} // closed when the other qbs is started
	goOn           chan struct{} // and then found not to start
}

func (r *replaced) does(what string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did = append(r.did, what)
}

type (
	keepForgejo     struct{ *replaced }
	handOverForgejo struct{ *replaced }
	leaveForgejo    struct{ *replaced }
	startSuccessor  struct{ *replaced }
	keepNoVersions  struct{}
	updateAtOnce    struct{}
	aNewerIsThere   struct{}
	updatesByButton struct{}
)

func (k keepForgejo) Execute(ctx context.Context) error {
	k.looks.Add(1)
	k.running.Add(1)
	defer k.running.Add(-1)
	<-ctx.Done() // it is still starting Forgejo
	return ctx.Err()
}

func (h handOverForgejo) Execute() {
	if h.running.Load() != 0 {
		h.does("let go while a look ran")
	}
	h.does("let go")
}

func (l leaveForgejo) Execute(context.Context) error { l.does("left"); return nil }

func (s startSuccessor) Execute([]net.Listener) error {
	s.does("started")
	close(s.started)
	<-s.goOn
	return errors.New("it does not start")
}

func (keepNoVersions) Execute(func() bool) error { return nil }

type saveNoNotes struct{}

func (saveNoNotes) Execute(context.Context) error { return nil }

func (updateAtOnce) Execute(workflows.UpdateEverythingInput) workflows.UpdatedEverything {
	return workflows.UpdatedEverything{}
}

func (aNewerIsThere) Execute(overview.Running) overview.Version {
	return overview.Version{Running: "1.2.3", Released: true, Installed: "1.3.0"}
}

func (updatesByButton) Execute() selfupdate.Way { return selfupdate.ByButton }

// asks returns what asks the qbs behind listener, as the browser that it let in does.
func asks(t *testing.T, listener net.Listener, port string, key overview.Key) func(method, path string) string {
	jar, _ := cookiejar.New(nil)
	b := &http.Client{Jar: jar, Timeout: 20 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", listener.Addr().String())
	}}}
	return func(method, path string) string {
		t.Helper()
		req, err := http.NewRequest(method, "http://qbs.localhost:"+port+path, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/html,*/*")
		if path == "/api/stop" {
			req.Header.Set("Authorization", "qbs once."+key.Asks("POST /api/stop", port, "once"))
		}
		res, err := b.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		said, _ := io.ReadAll(res.Body)
		return string(said)
	}
}

// On Windows the older qbs stays as a process while the newer one runs. It must not look after
// Forgejo then, nor count as one that uses it, or the newer one could never end it.
func TestAReplacedQbsLetsGoOfForgejoAndTakesItBack(t *testing.T) {
	r := &replaced{started: make(chan struct{}), goOn: make(chan struct{})}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	key := overview.Key("a key of this test, long enough.")
	qbs := presentation.App{
		Open: func(string) presentation.Page {
			return presentation.Page{Changing: &sync.Mutex{}, KeepVersions: keepNoVersions{}, OpenLanes: func() {}, CloseLanes: func() {},
				Saving:  presentation.NoteSaving{SaveNotes: saveNoNotes{}},
				Forgejo: presentation.ForgejoSetup{KeepForgejo: keepForgejo{r}, LeaveForgejo: leaveForgejo{r}, HandOverForgejo: handOverForgejo{r}}}
		},
		ShowVersion: aNewerIsThere{}, ShowUpdateWay: updatesByButton{}, UpdateEverything: updateAtOnce{}, StartSuccessor: startSuccessor{r},
	}
	ended := make(chan error, 1)
	go func() {
		ended <- qbs.Serve([]net.Listener{listener}, port, key, overview.Running{Started: time.Now().Add(-time.Second)})
	}()
	ask := asks(t, listener, port, key)
	until := func(what string, yes func() bool) {
		t.Helper()
		for range 500 {
			if yes() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("it never came to this: ", what)
	}
	until("a look runs", func() bool { return r.running.Load() == 1 })
	ask("GET", "/?ticket="+key.Ticket(port, time.Now()))
	ask("POST", "/api/update")
	until("the newer one waits", func() bool { return strings.Contains(ask("GET", "/api/update"), `"restart":"1.3.0"`) })
	if said := ask("POST", "/api/restart"); !strings.Contains(said, `"ticket"`) {
		t.Fatal(said)
	}
	select {
	case <-r.started:
	case <-time.After(20 * time.Second):
		t.Fatal("the other one is not started")
	}
	if n := r.running.Load(); n != 0 {
		t.Errorf("%d looks run while another qbs is in its place", n)
	}
	r.mu.Lock()
	if did := strings.Join(r.did, ", "); did != "let go, started" {
		t.Errorf("it did %q", did)
	}
	r.mu.Unlock()

	close(r.goOn) // the other one does not start, so this one goes on
	until("it answers again", func() bool { return strings.Contains(ask("GET", "/api/update"), `"busy":false`) })
	// It takes Forgejo back without waiting for the next look.
	until("it looks after Forgejo again", func() bool { return r.looks.Load() == 2 && r.running.Load() == 1 })
	ask("POST", "/api/stop")
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("it does not stop")
	}
	if did := strings.Join(r.did, ", "); did != "let go, started, left" {
		t.Errorf("in all it did %q", did)
	}
}
