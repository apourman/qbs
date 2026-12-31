package domain_test

import (
	"strings"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

func asking() lanes.Worker {
	w := lanes.Worker{ID: "1", Item: "001-crane", Title: "Crane", State: lanes.Working, From: lanes.Start{Commit: "abc"}, Started: time.Now()}
	w.Finish(lanes.Report{Question: "Which colour?", Left: []string{"Windows"}}, "def", nil, false)
	return w
}

func TestAWorkerThatAsksWaitsForItsAnswer(t *testing.T) {
	w := asking()
	if w.State != lanes.Asking || !w.ByChat || w.WaitsForCheck() || w.CanCarryOn() {
		t.Fatalf("it is %+v", w)
	}
	if w.Refusal() == "" || w.ChatRefusal() == "" || w.CarryOn(false) == "" {
		t.Error("its work could be brought in, or go on without the answer")
	}
	done := lanes.Worker{ID: "2", State: lanes.Finished, Made: "abc", Report: lanes.Report{Left: []string{"Windows"}}}
	if current := lanes.Current([]lanes.Worker{done, w}, time.Now()); current[0].ID != "1" {
		t.Errorf("a lane shows %+v first", current[0])
	}
	var chat lanes.Chat
	chat.WorkerEnded(w)
	// Its words reach the chat only as the answer of a tool.
	if heard := chat.Hear(); !strings.Contains(heard, "Worker 1 asks") || strings.Contains(heard, "colour") {
		t.Errorf("the chat hears %q", heard)
	}
	if again, refusal := w.Tell("Blue", false); !again || refusal != "" || w.State != lanes.Working || !strings.HasPrefix(w.Next(), "The answer to your question: Blue") {
		t.Errorf("answered: %v %q %+v", again, refusal, w)
	}
}

func TestAnItemWhoseWorkerAsksKeepsItsFilesAndItsPlace(t *testing.T) {
	list := listOf(one("001-crane", "a"), one("002-rope", "a"), one("003-mast", "b"))
	items := map[string]lanes.Standing{"001-crane": {Status: "doing"}, "002-rope": {Status: "open"}, "003-mast": {Status: "open"}}
	places := list.Places(items, []lanes.Worker{asking()})
	if places[0].State != lanes.Asks || !places[0].Begun() || places[0].Over() || places[1].State != lanes.Crowded || places[2].State != lanes.Next {
		t.Errorf("%+v", places)
	}
}
