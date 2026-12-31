package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// ListChange is what the user does with a list.
type ListChange string

const (
	StopList  ListChange = "stop"
	GoOnList  ListChange = "go-on"
	ClearList ListChange = "clear"
	// These are about one item.
	MoveUp  ListChange = "up"
	TakeOut ListChange = "out"
	PutBack ListChange = "back"
)

// ChangeListInput names the change, and the item that it is about, by its id.
type ChangeListInput struct {
	Project lanes.Project
	Change  ListChange
	Item    string
}

// ChangeListUseCase changes the list that a project's chat works through, as the user says. Only their
// own press may run it: what they stopped or took out, the chat cannot take up again.
type ChangeListUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	calls   lanes.Calls
	backlog lanes.Backlog
}

// NewChangeListUseCase returns the use case over kept, for the project that backlog is of.
func NewChangeListUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls, backlog lanes.Backlog) ChangeListUseCase {
	return ChangeListUseCase{kept, shift, calls, backlog}
}

// Execute has the chat hear of it. An item that is taken out while a worker is at it has that one stop,
// and what it made is kept: left names the worker when that is not in the project. The event is
// there when one that waited for an answer had made nothing, which nobody else ends.
func (u ChangeListUseCase) Execute(in ChangeListInput) (left string, ended *lanes.WorkerEnded, err error) {
	if err = u.change(in); err != nil {
		return "", nil, err
	}
	if in.Change == TakeOut {
		if ended, err = u.end(in); err != nil {
			return "", nil, err
		}
	}
	list, places, err := placesOf(u.lanes, u.shift, u.backlog, in.Project)
	if err != nil {
		return "", nil, err
	}
	if at := list.Has(in.Item); in.Change == TakeOut && at >= 0 && places[at].Outside() {
		left = places[at].Worker.ID
	}
	if in.Change != GoOnList && (in.Change != PutBack && in.Change != TakeOut || !list.StandsStill(places)) {
		return left, ended, nil
	}
	return left, ended, wake(u.lanes, u.calls, in.Project)
}

func (u ChangeListUseCase) change(in ChangeListInput) error {
	defer u.shift.Hold(in.Project, theList)()
	_, places, err := placesOf(u.lanes, u.shift, u.backlog, in.Project)
	if err != nil {
		return err
	}
	_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
		say := func(note, tell string) { c.Note(note); c.Tell(tell) }
		switch in.Change {
		case StopList:
			c.List.Stopped = true
			say("You stopped the list", "The user stopped the list. Start nothing more of it. Work that was started is still checked and brought in.")
			return
		case GoOnList:
			c.List.Stopped = false
			say("You had the list go on", "The user has the list go on, with what was stopped of it too. See with list what can be done now, and do it.")
			return
		case ClearList:
			c.List = lanes.List{}
			say("You cleared the list", "The user cleared the list. Start nothing more of it.")
			return
		}
		at := c.List.Has(in.Item)
		if at < 0 {
			return // it left the list since the page showed it
		}
		switch one := &c.List.Items[at]; in.Change {
		case MoveUp:
			c.List.Up(in.Item, places)
		case TakeOut:
			one.Out = true
			say("You took out: "+one.Title, "The user took item "+lanes.Number(in.Item)+" out of the list. Nobody is to work on it. Go on with the rest.")
		case PutBack:
			one.Out = false
			say("You put back: "+one.Title, "The user put item "+lanes.Number(in.Item)+" back on the list. See with list what can be done now.")
		}
	})
	return err
}

// end has nobody at the item any more, and nobody go on with it at Carry on or with an answer.
func (u ChangeListUseCase) end(in ChangeListInput) (ended *lanes.WorkerEnded, err error) {
	workers, err := u.lanes.Workers(in.Project)
	for _, worker := range workers {
		if err != nil || worker.Item != in.Item {
			continue
		}
		if u.shift.On(in.Project, worker.ID) {
			u.shift.End(in.Project, worker.ID)
		}
		// Also one that asked just as it was ended.
		_, err = u.lanes.Update(in.Project, worker.ID, func(w *lanes.Worker) bool {
			asked := w.State == lanes.Asking
			if asked && w.Made == "" {
				ended = &lanes.WorkerEnded{Item: in.Item}
			}
			if asked || w.CutOff() {
				w.Leave()
				return true
			}
			return false
		})
	}
	return ended, err
}
