package domain

import (
	"path"
	"slices"
	"strings"
)

// List is the backlog items that the chat works through because the user told it to, in the order
// to take them. The chat makes it, and the user can change it at any time.
type List struct {
	Items []Listed
	// Stopped says that nothing more of it is started until the user says so.
	Stopped bool
}

// Listed is an item of a list.
type Listed struct {
	// Item is its id, and Title what it was called when it came on the list.
	Item, Title string
	// Touches names the files and folders that it is to change, as the chat expects.
	Touches []string
	// Out says that the user took it out.
	Out bool
	// Left is why the chat does not have it built, or "".
	Left string
}

// Standing is what the backlog says of an item.
type Standing struct {
	Title, Status string
	// WaitsOn has the numbers of the items that have to be done before it, or is "".
	WaitsOn string
	// Untriaged says that no person has looked at it yet, so what it says is nobody's order.
	Untriaged bool
}

// Refusal says why the chat does not take the item up, or "".
func (s Standing) Refusal() string {
	switch {
	case s.Status == "done" || s.Status == "dropped":
		return "It is " + s.Status + ". The user opens it again if they want it built."
	case s.Untriaged:
		return "Nobody has looked at it yet. A person has to set its status to open first."
	}
	return ""
}

// Backlog is that of a project.
type Backlog interface {
	// Standings returns its items by their ids.
	Standings() (map[string]Standing, error)
}

// PlaceState is how an item of a list is coming on.
type PlaceState string

const (
	// Next is one that nothing but its turn holds up.
	Next PlaceState = "next"
	// Blocked is one that waits for others to be done.
	Blocked PlaceState = "blocked"
	// Crowded is one whose files another item is changing.
	Crowded PlaceState = "crowded"
	// AtWork has a worker, and Ended one that ended and whose work is not in the project.
	AtWork PlaceState = "working"
	Ended  PlaceState = "ended"
	// Asks has a worker that waits for an answer.
	Asks PlaceState = "asking"
	// The others are over for the list. Unchecked is in the project and waits for the user's check.
	Unchecked PlaceState = "check"
	Done      PlaceState = "done"
	Dropped   PlaceState = "dropped"
	TakenOut  PlaceState = "out"
	GivenUp   PlaceState = "left"
	// Gone is not in the backlog any more.
	Gone PlaceState = "gone"
)

// Place is an item of a list as it is now.
type Place struct {
	Listed
	State PlaceState
	// Behind has the numbers of the items that it waits for.
	Behind string
	// Worker is the latest that built it, or has no ID.
	Worker Worker
}

// Over reports whether the list is done with it.
func (p Place) Over() bool {
	return !slices.Contains([]PlaceState{Next, Blocked, Crowded, AtWork, Ended, Asks}, p.State)
}

// Begun reports whether its turn has come.
func (p Place) Begun() bool {
	return p.Over() || p.State == AtWork || p.State == Ended || p.State == Asks
}

// Outside reports whether a worker made something for it that is not in the project.
func (p Place) Outside() bool { return p.Worker.Made != "" && p.Worker.Brought.Commit == "" }

// holds reports whether its files are being changed: from when it is started until its work is in the
// project or given up. A worker that was cut off goes on with them at a press of the user's.
func (p Place) holds() bool {
	return p.State == AtWork || p.State == Asks || p.State == Ended && (p.Outside() || p.Worker.CutOff())
}

// Places returns the items of l as items and workers say, which are all of one project. What the
// user marked as done is done, also when what a worker made for it is not in the project.
func (l List) Places(items map[string]Standing, workers []Worker) []Place {
	latest := map[string]Worker{}
	for _, w := range workers {
		latest[w.Item] = w
	}
	places := make([]Place, len(l.Items))
	for i, one := range l.Items {
		now, there := items[one.Item]
		w := latest[one.Item]
		p := Place{Listed: one, Worker: w}
		if there {
			p.Title = now.Title
		}
		switch {
		case !there:
			p.State = Gone
		case now.Status == "done":
			p.State = Done
		case now.Status == "dropped":
			p.State = Dropped
		case w.State == Working:
			p.State = AtWork
		case w.BroughtUnchecked():
			p.State = Unchecked
		case one.Out:
			p.State = TakenOut
		case one.Left != "":
			p.State = GivenUp
		case w.State == Asking:
			p.State = Asks
		case now.WaitsOn != "" && !p.Outside():
			p.State, p.Behind = Blocked, now.WaitsOn
		case w.ID != "" && w.Brought.Commit == "":
			p.State = Ended
		default:
			p.State = Next
		}
		places[i] = p
	}
	for i := range places {
		p := &places[i]
		if p.State != Next && p.State != Ended {
			continue
		}
		for _, other := range places {
			// One that ended may go on beside another that ended, or both would wait for ever.
			held := other.holds() && (p.State == Next || other.State == AtWork)
			if other.Item != p.Item && held && touch(p.touched(), other.touched()) {
				p.Behind = Number(other.Item)
				if p.State == Next {
					p.State = Crowded
				}
				break
			}
		}
	}
	return places
}

// Going reports whether one of places can be started or decided on.
func (l List) Going(places []Place) bool {
	return !l.Stopped && slices.ContainsFunc(places, func(p Place) bool { return p.State == Next || p.State == Ended })
}

// StandsStill reports whether that is so and nobody is at any of them, whose end would have the chat go on.
func (l List) StandsStill(places []Place) bool {
	return l.Going(places) && !slices.ContainsFunc(places, func(p Place) bool { return p.State == AtWork })
}

// AllOver reports whether nothing of places is left to do.
func AllOver(places []Place) bool {
	return !slices.ContainsFunc(places, func(p Place) bool { return !p.Over() })
}

// Has returns where item is on l, or -1.
func (l List) Has(item string) int {
	return slices.IndexFunc(l.Items, func(one Listed) bool { return one.Item == item })
}

// renew makes room for a new list when l is all over, as places says. What the user took out stays out.
func (l *List) renew(places []Place) []Place {
	if !AllOver(places) {
		return places
	}
	*l = List{}
	places = slices.DeleteFunc(slices.Clone(places), func(p Place) bool { return p.State != TakenOut })
	for _, p := range places {
		l.Items = append(l.Items, p.Listed)
	}
	return places
}

// Put has items come in their order, before those that have not begun. One that was on the list
// before moves there, and stays out when the user took it out. places are those of l.
func (l *List) Put(items []Listed, places []Place) {
	places = l.renew(places)
	var begun, later []Listed
	for i, one := range l.Items {
		switch at := slices.IndexFunc(items, func(new Listed) bool { return new.Item == one.Item }); {
		case at >= 0:
			items[at].Out = one.Out
			if len(items[at].Touches) == 0 {
				items[at].Touches = one.Touches
			}
		case places[i].Begun():
			begun = append(begun, one)
		default:
			later = append(later, one)
		}
	}
	l.Items = slices.Concat(begun, items, later)
}

// Add has item come last, unless it is on l already. places are those of l.
func (l *List) Add(item Listed, places []Place) {
	if l.Has(item.Item) >= 0 {
		return
	}
	l.renew(places)
	l.Items = append(l.Items, item)
}

// Up moves item before the one that would be started before it. places are those of l.
func (l *List) Up(item string, places []Place) {
	at := l.Has(item)
	for i := at - 1; i >= 0; i-- {
		if !places[i].Begun() {
			one := l.Items[at]
			l.Items = slices.Insert(slices.Delete(l.Items, at, at+1), i, one)
			return
		}
	}
}

const (
	outRefusal     = "The user took this item out of the list. Only they can put it back, beside the list."
	stoppedRefusal = "The list is stopped, so nothing of it is started. The user has it go on by pressing Go on beside it. Tell them so."
)

// refusal says why nobody is to work on p at the moment, whoever's turn it is, or "".
func (p Place) refusal() string {
	switch {
	case p.State == TakenOut:
		return outRefusal
	case p.State == GivenUp:
		return "You left this item. Put it on the list again first."
	case p.State == Blocked:
		return "This item waits for " + p.Behind + ", which has to be done first. Leave it waiting and go on with the rest."
	case p.Behind != "":
		return "This item touches the same files as " + p.Behind + ", whose work is not in the project yet. Take it once that one is in the project or left."
	}
	return ""
}

// Refusal says why the chat cannot have item built now, or "". places are those of l, which has it.
func (l List) Refusal(places []Place, item string) string {
	at := l.Has(item)
	p := places[at]
	switch refusal := p.refusal(); {
	case p.State == TakenOut:
		return refusal
	case l.Stopped:
		return stoppedRefusal
	case refusal != "":
		return refusal
	case p.State == AtWork:
		return "A worker is at this already."
	case p.Over():
		return "This item is over for the list."
	case p.State == Next:
		for _, earlier := range places[:at] {
			if earlier.State == Next {
				return "Item " + Number(earlier.Item) + " comes first on the list. Start that one, or use leave_item for it."
			}
		}
	}
	return ""
}

// TellRefusal says why the chat cannot have w, which ended, go on with its item, or "".
func (l List) TellRefusal(places []Place, w Worker) string {
	at := l.Has(w.Item)
	switch {
	case at < 0 || places[at].State == AtWork:
		return ""
	case l.Stopped && w.State == Stopped && places[at].State != TakenOut:
		return stoppedRefusal
	}
	return places[at].refusal()
}

// LeaveRefusal says why the chat cannot give item up, or "".
func (l List) LeaveRefusal(places []Place, item string) string {
	at := l.Has(item)
	switch {
	case at < 0:
		return "This item is not on the list."
	case l.Stopped:
		return "The list is stopped. What is on it stays as it is until the user has it go on."
	case places[at].State == AtWork:
		return "A worker is at it. Wait until it ended, or stop it first."
	case places[at].Over():
		return "This item is over for the list already."
	}
	return ""
}

// BringInRefusal says why the chat cannot bring in work on item, or "".
func (l List) BringInRefusal(item string) string {
	if at := l.Has(item); at >= 0 && l.Items[at].Out {
		return outRefusal
	}
	return ""
}

// Number is that of the item with this id.
func Number(item string) string {
	number, _, _ := strings.Cut(item, "-")
	return number
}

// touched is what it is to change and what its worker is known to have changed.
func (p Place) touched() []string {
	touched := slices.Clone(p.Touches)
	if p.holds() {
		for _, change := range p.Worker.Changes {
			touched = append(touched, change.Path)
		}
	}
	return touched
}

// touch reports whether a path of a is one of b, or either is in the other. One that names
// nothing may touch anything.
func touch(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	for _, one := range a {
		for _, other := range b {
			if one, other := spot(one), spot(other); strings.HasPrefix(one, other) || strings.HasPrefix(other, one) {
				return true
			}
		}
	}
	return false
}

// spot is a path as a folder that others can be in. Of one with a pattern it is the folder before that.
func spot(name string) string {
	name = path.Clean("/" + strings.ToLower(strings.ReplaceAll(name, `\`, "/")))
	if i := strings.IndexAny(name, "*?[{"); i >= 0 {
		name = path.Dir(name[:i] + "x")
	}
	return strings.TrimSuffix(name, "/") + "/"
}
