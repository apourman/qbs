package domain_test

import (
	"slices"
	"testing"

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
		"nothing holds it up":                  {now: &open, want: lanes.Next},
		"it waits for another":                 {now: &lanes.Standing{Status: "open", WaitsOn: "002"}, want: lanes.Blocked},
		"a worker is at it":                    {now: &open, workers: []lanes.Worker{{State: lanes.Working}}, want: lanes.AtWork},
		"its worker failed":                    {now: &open, workers: []lanes.Worker{{State: lanes.Failed}}, want: lanes.Ended},
		"its work waits to come in":            {now: &open, workers: []lanes.Worker{{State: lanes.Finished, Made: "abc"}}, want: lanes.Ended},
		"it waits for the user's check":        {now: &lanes.Standing{Status: "doing"}, workers: []lanes.Worker{{State: lanes.Finished, Made: "abc", Brought: brought, Report: left}}, want: lanes.Unchecked, over: true},
		"it was built before and reopened":     {now: &open, workers: []lanes.Worker{{State: lanes.Finished, Made: "abc", Brought: brought}}, want: lanes.Next},
		"it waits again since it was reopened": {now: &lanes.Standing{Status: "open", WaitsOn: "002"}, workers: []lanes.Worker{{State: lanes.Finished, Made: "abc", Brought: brought}}, want: lanes.Blocked},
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
		"work that goes on at Carry on":      {[]string{"crane.js"}, []string{"crane.js"}, lanes.Worker{State: lanes.Failed, Trouble: lanes.ErrClosing}, true},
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
		places := list.Places(items, nil)
		for _, p := range places {
			if list.Refusal(places, p.Item) == "" {
				got = append(got, p.Item)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q can start", when, got)
		}
	}
	may("at first, one that waits holds up nobody", "002-b")
	list.Up("004-d", list.Places(items, nil))
	list.Up("004-d", list.Places(items, nil))
	may("after the user moved the last one up", "004-d")
	list.Items[list.Has("004-d")].Out = true
	may("after they took it out", "002-b")
	list.Put([]lanes.Listed{one("003-c"), one("004-d")}, list.Places(items, nil))
	if may("after the chat put others first", "003-c"); !list.Items[list.Has("004-d")].Out || len(list.Items[list.Has("003-c")].Touches) != 1 {
		t.Errorf("the chat undid what was there: %+v", list)
	}
	list.Stopped = true
	may("after they stopped it")
	list.Items[list.Has("002-b")].Left = "It needs a key."
	list.Stopped = false
	may("one that the chat left has to come on the list again", "003-c")
	for id := range items {
		items[id] = lanes.Standing{Status: "done"}
	}
	items["005-e"] = lanes.Standing{Status: "open"}
	list.Put([]lanes.Listed{one("005-e", "e")}, list.Places(items, nil))
	if may("a new list", "005-e"); len(list.Items) != 1 {
		t.Errorf("the one that is over is still in it: %+v", list)
	}
}

// What is over makes room for a new list, but the user's word stays.
func TestANewListKeepsWhatTheUserTookOut(t *testing.T) {
	items := map[string]lanes.Standing{"001-a": {Status: "done"}, "002-b": {Status: "open"}, "003-c": {Status: "open"}}
	for name, take := range map[string]func(*lanes.List, []lanes.Place){
		"put":     func(l *lanes.List, places []lanes.Place) { l.Put([]lanes.Listed{one("002-b", "b")}, places) },
		"started": func(l *lanes.List, places []lanes.Place) { l.Add(one("003-c", "c"), places) },
	} {
		list := listOf(one("001-a", "a"), lanes.Listed{Item: "002-b", Out: true})
		take(&list, list.Places(items, nil))
		if list.Has("001-a") >= 0 || list.Refusal(list.Places(items, nil), "002-b") == "" || list.BringInRefusal("002-b") == "" {
			t.Errorf("%s: %+v", name, list)
		}
	}
}

func TestOneMovesUpPastWhatHasBegun(t *testing.T) {
	items := map[string]lanes.Standing{"001-a": {Status: "open"}, "002-b": {Status: "done"}, "003-c": {Status: "open"}}
	list := listOf(one("001-a"), one("002-b"), one("003-c"))
	list.Up("003-c", list.Places(items, nil))
	if list.Has("003-c") != 0 {
		t.Errorf("the order is %+v", list.Items)
	}
}

func TestWhenTheChatCanHaveAWorkerGoOn(t *testing.T) {
	items := map[string]lanes.Standing{"001-crane": {Status: "doing"}, "002-rope": {Status: "doing"}}
	ended := lanes.Worker{ID: "1", Item: "001-crane", State: lanes.Finished, Made: "abc"}
	other := lanes.Worker{ID: "2", Item: "002-rope", State: lanes.Finished, Made: "def"}
	for name, c := range map[string]struct {
		change  func(l *lanes.List, first, second *lanes.Worker)
		refused bool
	}{
		// Each could otherwise wait for the other for ever.
		"both ended with the same files":   {func(*lanes.List, *lanes.Worker, *lanes.Worker) {}, false},
		"the other one is at them":         {func(_ *lanes.List, _, second *lanes.Worker) { second.State = lanes.Working }, true},
		"the user took it out":             {func(l *lanes.List, _, _ *lanes.Worker) { l.Items[0].Out = true }, true},
		"the chat left it":                 {func(l *lanes.List, _, _ *lanes.Worker) { l.Items[0].Left = "x" }, true},
		"the list is stopped":              {func(l *lanes.List, _, _ *lanes.Worker) { l.Stopped = true }, false},
		"the list and it were stopped":     {func(l *lanes.List, first, _ *lanes.Worker) { l.Stopped, first.State = true, lanes.Stopped }, true},
		"it is not of an item on the list": {func(l *lanes.List, _, _ *lanes.Worker) { l.Items = l.Items[1:]; l.Stopped = true }, false},
	} {
		list, first, second := listOf(one("001-crane", "main.go"), one("002-rope", "main.go")), ended, other
		c.change(&list, &first, &second)
		if got := list.TellRefusal(list.Places(items, []lanes.Worker{first, second}), first); (got != "") != c.refused {
			t.Errorf("%s: %q", name, got)
		}
	}
}
