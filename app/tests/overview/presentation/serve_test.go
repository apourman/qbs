package presentation_test

import (
	"cmp"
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
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// replaced is a qbs with a Forgejo, whose place another qbs takes.
type replaced struct {
	// looks counts the looks at Forgejo, of which one runs until it is given up.
	looks, running atomic.Int32
	mu             sync.Mutex
	did            []string
	started        chan struct{} // closed when the other qbs is started
	goOn           chan struct{} // and then found not to start
	fails          error         // why, or nil for no reason of note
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
	return cmp.Or(s.fails, errors.New("it does not start"))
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
func asks(t *testing.T, listener net.Listener, port string, key overview.Key) func(method, path string, body ...string) string {
	jar, _ := cookiejar.New(nil)
	b := &http.Client{Jar: jar, Timeout: machine.Patience, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", listener.Addr().String())
	}}}
	return func(method, path string, body ...string) string {
		t.Helper()
		req, err := http.NewRequest(method, "http://qbs.localhost:"+port+path, strings.NewReader(append(body, "{}")[0]))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/html,*/*")
		if path == "/api/stop" || path == "/api/app" {
			req.Header.Set("Authorization", "qbs once."+key.Asks(method+" "+path, port, "once"))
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
	r := &replaced{started: make(chan struct{}), goOn: make(chan struct{}), fails: shared.TakenForVirus{Err: errors.New("no")}}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	key := overview.Key("a key of this test, long enough.")
	qbs := presentation.App{
		Open: func(string) presentation.Page {
			return presentation.Page{Changing: &sync.Mutex{}, KeepVersions: keepNoVersions{}, OpenLanes: func() {}, CloseLanes: func() {},
				LeavingLanes: func() {}, AtWork: func() string { return "" },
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
		if !machine.Until(yes) {
			t.Fatal("it never came to this: ", what)
		}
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
	case <-time.After(machine.Patience):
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
	until("it says why", func() bool { return strings.Contains(ask("GET", "/api/update"), selfupdate.TakenForVirus) })
	// It takes Forgejo back without waiting for the next look.
	until("it looks after Forgejo again", func() bool { return r.looks.Load() == 2 && r.running.Load() == 1 })
	ask("POST", "/api/stop")
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(machine.Patience):
		t.Fatal("it does not stop")
	}
	if did := strings.Join(r.did, ", "); did != "let go, started, left" {
		t.Errorf("in all it did %q", did)
	}
}

// A restart ends every worker, so it asks first, and saving what they made may take minutes,
// while the page and its ticket for the new qbs allow 30 seconds.
func TestARestartAsksFirstAndGivesItsTicketOnceTheWorkIsSaved(t *testing.T) {
	const words = "1 worker is at work."
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	key := overview.Key("a key of this test, long enough.")
	r := &replaced{started: make(chan struct{}), goOn: make(chan struct{})}
	saving, saved := make(chan struct{}), make(chan struct{})
	var closes, opens atomic.Int32
	var idle atomic.Bool
	changing, changed := make(chan struct{}), make(chan struct{})
	qbs := presentation.App{
		Open: func(string) presentation.Page {
			return presentation.Page{Changing: &sync.Mutex{}, KeepVersions: keepNoVersions{},
				OpenLanes: func() { opens.Add(1) },
				CloseLanes: func() {
					if closes.Add(1) == 1 {
						close(saving)
						<-saved
					}
				},
				LeavingLanes: func() {},
				AtWork: func() string {
					if idle.Load() {
						return ""
					}
					return words
				},
				Lanes: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
					close(changing)
					<-changed
				}),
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
	ask("GET", "/?ticket="+key.Ticket(port, time.Now()))
	if said := ask("GET", "/api/update"); !strings.Contains(said, words) {
		t.Error("the page is not told who is at work:", said)
	}
	ask("POST", "/api/update")
	if !machine.Until(func() bool { return strings.Contains(ask("GET", "/api/update"), `"restart":"1.3.0"`) }) {
		t.Fatal("no newer one waits")
	}
	if said := ask("POST", "/api/restart"); !strings.Contains(said, words) || strings.Contains(said, "ticket") {
		t.Fatal("it restarts without the user's word:", said)
	}
	if closes.Load() != 0 {
		t.Fatal("the workers were ended without the user's word")
	}
	// Somebody may begin to work while a restart waits for a change to end.
	idle.Store(true)
	change, answered := make(chan string, 1), make(chan string, 1)
	go func() { change <- ask("POST", "/api/lanes/say") }()
	<-changing
	go func() { answered <- ask("POST", "/api/restart") }()
	if !machine.Until(func() bool { return strings.Contains(ask("POST", "/api/nothing"), "restarting") }) {
		t.Fatal("the restart does not wait for the change")
	}
	idle.Store(false)
	close(changed)
	<-change
	if said := <-answered; !strings.Contains(said, words) || closes.Load() != 0 {
		t.Fatal("it restarts over who began meanwhile:", said)
	}
	// However long the user thinks, another start of qbs does not end this one under them.
	time.Sleep(2100 * time.Millisecond)
	if said := ask("GET", "/api/app"); !strings.Contains(said, `"updating":true`) || !strings.Contains(said, words) {
		t.Error("another qbs would stop it, or not learn who is at work:", said)
	}
	answer := make(chan string, 1)
	go func() { answer <- ask("POST", "/api/restart", `{"now":true}`) }()
	select {
	case <-saving:
	case said := <-answer:
		t.Fatal("it answered before anything was saved:", said)
	case <-time.After(machine.Patience):
		t.Fatal("nothing is saved")
	}
	select {
	case said := <-answer:
		t.Fatal("the ticket is there while the work is being saved:", said)
	case <-time.After(100 * time.Millisecond):
	}
	// The page still answers, and nothing new is begun meanwhile.
	if said := ask("GET", "/api/update"); !strings.Contains(said, `"restart":"1.3.0"`) {
		t.Error(said)
	}
	if said := ask("POST", "/api/update"); !strings.Contains(said, "restarting") {
		t.Error("something new was begun while saving:", said)
	}
	close(saved)
	select {
	case said := <-answer:
		if !strings.Contains(said, `"ticket"`) {
			t.Fatal(said)
		}
	case <-time.After(machine.Patience):
		t.Fatal("no ticket")
	}
	<-r.started
	close(r.goOn) // the other one does not start, so this one goes on, and takes its lanes back
	if !machine.Until(func() bool { return opens.Load() == 2 }) {
		t.Error("the lanes are not taken back")
	}
	ask("POST", "/api/stop")
	select {
	case <-ended:
	case <-time.After(machine.Patience):
		t.Fatal("it does not stop")
	}
}
