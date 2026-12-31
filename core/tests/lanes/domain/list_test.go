package domain_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

func listOf(items ...lanes.Listed) lanes.List { return lanes.List{Items: items} }

func one(item string, touches ...string) lanes.Listed {
	return lanes.Listed{Item: item, Touches: touches}
}

func TestHowEachItemOfAListIsComingOn(t *testing.T) {
	left := lanes.Report{Left: []string{"Windows"}}
	brought := lanes.Brought{Branch: "next", Commit: "def"}
	open := lanes.Standing{Status: "open"}
	for name, c := range map[string]struct {
		listed  lanes.Listed
		now     *lanes.Standing
		workers []lanes.Worker
		want    lanes.PlaceState
		over    bool
	}{
		"nothing holds it up":              {now: &open, want: lanes.Next},
		"it waits for another":             {now: &lanes.Standing{Status: "open", WaitsOn: "002"}, want: lanes.Blocked},
		"a worker is at it":                {now: &open, workers: []lanes.Worker{{State: lanes.Working}}, want: lanes.AtWork},
		"its worker failed":                {now: &open, workers: []lanes.Worker{{State: lanes.Failed}}, want: lanes.Ended},
		"its work waits to come in":        {now: &open, workers: []lanes.Worker{{State: lanes.Finished, Made: "abc"}}, want: lanes.Ended},
		"it waits for the user's check":    {now: &lanes.Standing{Status: "doing"}, workers: []lanes.Worker{{State: lanes.Finished, Made: "abc", Brought: brought, Report: left}}, want: lanes.Unchecked, over: true},
		"it was built before and reopened": {now: &open, workers: []lanes.Worker{{State: lanes.Finished, Made: "abc", Brought: brought}}, want: lanes.Next},
		// The user's word counts: they may have done it in another way.
		"the user marked it as done": {now: &lanes.Standing{Status: "done"}, workers: []lanes.Worker{{State: lanes.Finished, Made: "abc"}}, want: lanes.Done, over: true},
		"it was dropped":             {now: &lanes.Standing{Status: "dropped"}, want: lanes.Dropped, over: true},
		"it is not there any more":   {want: lanes.Gone, over: true},
		"the user took it out":       {listed: lanes.Listed{Out: true}, now: &open, want: lanes.TakenOut, over: true},
		"the chat left it":           {listed: lanes.Listed{Left: "It needs a key."}, now: &open, want: lanes.GivenUp, over: true},
	} {
		c.listed.Item = "001-crane"
		items := map[string]lanes.Standing{}
		if c.now != nil {
			items["001-crane"] = *c.now
		}
		for i := range c.workers {
			c.workers[i].ID, c.workers[i].Item = "1", "001-crane"
		}
		if got := listOf(c.listed).Places(items, c.workers)[0]; got.State != c.want || got.Over() != c.over {
			t.Errorf("%s: %q, over %v", name, got.State, got.Over())
		}
	}
}

func TestItemsThatTouchTheSameFilesAreNotBuiltAtOnce(t *testing.T) {
	items := map[string]lanes.Standing{"001-crane": {Status: "doing"}, "002-rope": {Status: "open"}}
	for name, c := range map[string]struct {
		first, second []string
		worker        lanes.Worker
		crowded       bool
	}{
		"different files":                    {[]string{"crane.js"}, []string{"rope.js"}, lanes.Worker{State: lanes.Working}, false},
		"one file":                           {[]string{"a.js", "dock/crane.js"}, []string{"dock/crane.js"}, lanes.Worker{State: lanes.Working}, true},
		"a folder and what is in it":         {[]string{"dock/"}, []string{`Dock\crane.js`}, lanes.Worker{State: lanes.Working}, true},
		"names that begin alike":             {[]string{"dock"}, []string{"docks/crane.js"}, lanes.Worker{State: lanes.Working}, false},
		"a pattern":                          {[]string{"dock/*.js"}, []string{"dock/crane.js"}, lanes.Worker{State: lanes.Working}, true},
		"nobody knows which":                 {nil, []string{"rope.js"}, lanes.Worker{State: lanes.Working}, true},
		"anything":                           {[]string{"."}, []string{"rope.js"}, lanes.Worker{State: lanes.Working}, true},
		"work that is not in the project":    {[]string{"crane.js"}, []string{"crane.js"}, lanes.Worker{State: lanes.Finished, Made: "abc"}, true},
		"what it changed beside what it was": {[]string{"crane.js"}, []string{"rope.js"}, lanes.Worker{State: lanes.Finished, Made: "abc", Changes: []lanes.Change{{Path: "rope.js"}}}, true},
		"work that came to nothing":          {[]string{"crane.js"}, []string{"crane.js"}, lanes.Worker{State: lanes.Failed}, false},
		"work that is in the project":        {[]string{"crane.js"}, []string{"crane.js"}, lanes.Worker{State: lanes.Finished, Made: "abc", Brought: lanes.Brought{Commit: "def"}, Report: lanes.Report{Left: []string{"x"}}}, false},
	} {
		c.worker.ID, c.worker.Item = "1", "001-crane"
		list := listOf(one("001-crane", c.first...), one("002-rope", c.second...))
		places := list.Places(items, []lanes.Worker{c.worker})
		if got := places[1].State == lanes.Crowded; got != c.crowded || (list.Refusal(places, "002-rope") != "") != c.crowded {
			t.Errorf("%s: it is %q", name, places[1].State)
		}
	}
}

func TestTheListSaysWhoseTurnItIs(t *testing.T) {
	items := map[string]lanes.Standing{"001-a": {Status: "open", WaitsOn: "009"}, "002-b": {Status: "open"}, "003-c": {Status: "open"}, "004-d": {Status: "open"}}
	list := listOf(one("001-a", "a"), one("002-b", "b"), one("003-c", "c"), one("004-d", "d"))
	may := func(when string, want ...string) {
		t.Helper()
		var got []string
		for _, p := range list.Places(items, nil) {
			if list.Refusal(list.Places(items, nil), p.Item) == "" {
				got = append(got, p.Item)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q can start", when, got)
		}
	}
	may("at first, one that waits holds up nobody", "002-b")
	list.Up("004-d")
	list.Up("004-d")
	may("after the user moved the last one up", "004-d")
	list.Items[list.Has("004-d")].Out = true
	may("after they took it out", "002-b")
	list.Put([]lanes.Listed{one("003-c"), one("004-d")}, list.Places(items, nil))
	if may("after the chat put others first", "003-c"); !list.Items[list.Has("004-d")].Out || len(list.Items[list.Has("003-c")].Touches) != 1 {
		t.Errorf("the chat undid what was there: %+v", list)
	}
	list.Stopped = true
	may("after they stopped it")
	for id := range items {
		items[id] = lanes.Standing{Status: "done"}
	}
	items["005-e"] = lanes.Standing{Status: "open"}
	list.Put([]lanes.Listed{one("005-e", "e")}, list.Places(items, nil))
	if may("a new list", "005-e"); len(list.Items) != 1 {
		t.Errorf("the one that is over is still in it: %+v", list)
	}
}

func TestAnItemSaysHowItsWorkEnded(t *testing.T) {
	w := lanes.Worker{State: lanes.Finished, Made: "abc", Brought: lanes.Brought{Branch: "next", Commit: "0123456789"},
		Report: lanes.Report{Summary: "There is a crane. !![x](https://pictures.example/p.png)", Checked: []string{"It lifts"}, Look: []string{"Its colour:\nartifacts/crane.png"}}}
	now := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	const want = `## Built by a worker (2026-12-30)

There is a crane. [x](https://pictures.example/p.png)

It is in the project, on the branch next (01234567). Nothing is left to check.

For you to judge:

- Its colour: artifacts/crane.png

What the worker checked:

- It lifts`
	if got := w.Ending(now); got != want {
		t.Errorf("it says %s", got)
	}
	w.Report.Left = []string{"The crane on Windows"}
	if got := w.Ending(now); !strings.Contains(got, "It is not done yet.\n\nWaiting for your check, since no sandbox can:\n\n- The crane on Windows") {
		t.Errorf("with something left it says %s", got)
	}
}
