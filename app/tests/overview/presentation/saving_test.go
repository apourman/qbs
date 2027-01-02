package presentation_test

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/apourman/qbs/app/overview/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	overview "github.com/apourman/qbs/core/overview/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// longSave goes on until it is cut off, and then for a moment, as Git does.
type longSave struct{ began, ended chan struct{} }

func (s longSave) Execute(ctx context.Context) error {
	close(s.began)
	<-ctx.Done()
	time.Sleep(50 * time.Millisecond)
	close(s.ended)
	return nil
}

type turnsOff struct{}

func (turnsOff) Execute(notes.SavingPlace) (notes.Refusal, error) { return "", nil }

// To send notes can take minutes, and Git would write on in the versions after qbs has ended.
func TestQbsCutsOffASaveBeforeItEnds(t *testing.T) {
	save, r := longSave{make(chan struct{}), make(chan struct{})}, &replaced{}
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
				Saving:  presentation.NoteSaving{SaveNotes: save, TurnOffSaving: turnsOff{}},
				Forgejo: presentation.ForgejoSetup{KeepForgejo: keepForgejo{r}, LeaveForgejo: leaveForgejo{r}, HandOverForgejo: handOverForgejo{r}}}
		},
		ShowVersion: aNewerIsThere{}, ShowUpdateWay: updatesByButton{}, UpdateEverything: updateAtOnce{},
	}
	ended := make(chan error, 1)
	go func() {
		ended <- qbs.Serve([]net.Listener{listener}, port, key, overview.Running{Started: time.Now().Add(-time.Second)})
	}()
	ask := asks(t, listener, port, key)
	ask("GET", "/?ticket="+key.Ticket(port, time.Now()))
	ask("POST", "/api/saving/off") // after each change on the page qbs saves at once
	<-save.began
	ask("POST", "/api/stop")
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(machine.Patience):
		t.Fatal("it does not stop")
	}
	select {
	case <-save.ended:
	default:
		t.Error("qbs ended while notes were being saved")
	}
}
