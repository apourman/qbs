package presentation_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/apourman/qbs/app/overview/presentation"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	"github.com/apourman/qbs/tools/testkit/browser"
)

// atWork is a Setup page of a qbs with a worker, for which a new release is out.
type atWork struct {
	mu  sync.Mutex
	did []string
	// waits says that the new qbs is installed already.
	waits bool
	// refusal is why the new qbs does not start, or "".
	refusal string
}

const whoIsAtWork = "1 worker is at work. Its work is saved when qbs restarts, and goes on at Carry on."

func (a *atWork) page() http.Handler {
	h := &host{}
	mux := http.NewServeMux()
	mux.Handle("/", presentation.Handler(presentation.Page{
		Lanes: noLanes{}.Handler(), Changing: &sync.Mutex{}, ShowOverview: noProjects{}, ListLostNotes: noneLost{}, ShowSetup: setupOf{h},
		Saving:    presentation.NoteSaving{ShowSaving: nothingSaved{}},
		Sandboxes: presentation.SandboxSetup{ShowSandboxes: show{&computer{}}},
		Forgejo:   presentation.ForgejoSetup{ShowForgejo: showForgejo{h}, StartForgejo: presentation.NewStarter(startForgejo{h})},
	}))
	say := func(w http.ResponseWriter, body string) {
		w.Header().Set("content-type", "application/json")
		fmt.Fprint(w, body)
	}
	mux.HandleFunc("GET /api/versions", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		installed := ""
		if a.waits {
			installed = "1.3.0"
		}
		say(w, fmt.Sprintf(`{"version":"1.2.3","released":true,"installed":%q,"inTerminal":false,"window":null}`, installed))
	})
	mux.HandleFunc("GET /api/update-check", func(w http.ResponseWriter, _ *http.Request) {
		say(w, `{"at":"2026-12-30T10:00:00Z","latest":"1.3.0","newer":true,"news":[],"page":"","command":""}`)
	})
	mux.HandleFunc("GET /api/update", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		ended, restart := "null", ""
		if a.waits {
			ended, restart = `"2026-12-30T10:00:00Z"`, "1.3.0"
		}
		refusal := ""
		if !a.waits && a.refusal != "" {
			ended, refusal = `"2026-12-30T10:00:00Z"`, a.refusal
		}
		view, _ := json.Marshal(whoIsAtWork)
		say(w, fmt.Sprintf(`{"button":true,"busy":false,"doing":"","ended":%s,"refusal":%q,"lines":[],"failed":false,"restart":%q,"atWork":%s}`, ended, refusal, restart, view))
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.did, a.waits = append(a.did, "update"), true
		say(w, `{"refusal":""}`)
	})
	mux.HandleFunc("POST /api/restart", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Now bool }
		_ = json.NewDecoder(r.Body).Decode(&body)
		a.mu.Lock()
		defer a.mu.Unlock()
		a.did = append(a.did, fmt.Sprintf("restart now=%t", body.Now))
		if !body.Now {
			said, _ := json.Marshal(map[string]string{"atWork": whoIsAtWork})
			say(w, string(said))
			return
		}
		a.waits = false // the new one, which knows of no update, is not there in this test
		say(w, `{"ticket":""}`)
	})
	mux.HandleFunc("GET /did", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, a.done()) })
	return mux
}

func (a *atWork) done() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return strings.Join(a.did, ", ")
}

func TestUpdateAsksWhileSomebodyWorks(t *testing.T) {
	a := &atWork{}
	if wrong := browser.Play(t, open+`
		(await until('the button', () => $('#update'))).click();
		await says('`+whoIsAtWork+`');
		$('#update-leave').click();
		await until('the button again', () => $('#update') && !$('#update-now'));
		$('#update').click();
		(await until('the question again', () => $('#update-now'))).click();
		while (!(await (await fetch('/did')).text()).includes('now=true')) await tick();
	`, a.page); wrong != "" {
		t.Error(wrong)
	}
	if did := a.done(); did != "update, restart now=true" {
		t.Error("it did", did)
	}
}

func TestARestartThatWaitsAsksWhileSomebodyWorks(t *testing.T) {
	a := &atWork{waits: true}
	if wrong := browser.Play(t, open+`
		await says('`+whoIsAtWork+`');
		(await until('the choice', () => $('#update-leave'))).click();
		await until('the way on', () => $('#go-on') && !$('#update-now'));
		await until('the way on, at the top too', () => $('#version').textContent.includes('Go on to 1.3.0'));
		$('#go-on').click();
		(await until('the question again', () => $('#update-now'))).click();
		while (!(await (await fetch('/did')).text()).includes('now=true')) await tick();
	`, a.page); wrong != "" {
		t.Error(wrong)
	}
	if did := a.done(); !strings.HasPrefix(did, "restart now=false, restart now=false, restart now=true") {
		t.Error("it did", did)
	}
}

// Windows can take the new qbs for a virus once it is in its place. The earlier one is there again
// then, and the page must not say that the new one waits.
func TestThePageSaysThatWindowsTookTheNewQbsForAVirus(t *testing.T) {
	a := &atWork{waits: true, refusal: selfupdate.TakenForVirus}
	if wrong := browser.Play(t, open+`
		(await until('the choice', () => $('#update-now'))).click();
		await until('why not', () => $('#updated')?.textContent === '`+selfupdate.TakenForVirus+`');
		check('a screen reader hears it', $('#said').textContent === '`+selfupdate.TakenForVirus+`');
		check('no new one waits: ' + $('#version').textContent, $('#version').textContent === 'Update to 1.3.0' && !$('#setup').textContent.includes('is installed'));
		check('it can be tried again', $('#update') && !$('#go-on'));
	`, a.page); wrong != "" {
		t.Error(wrong)
	}
}
