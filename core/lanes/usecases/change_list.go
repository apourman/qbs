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
	lanes lanes.Lanes
	shift lanes.Shift
	calls lanes.Calls
}

// NewChangeListUseCase returns the use case over kept.
func NewChangeListUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls) ChangeListUseCase {
	return ChangeListUseCase{kept, shift, calls}
}

// Execute has the chat hear of it. An item that is taken out while a worker is at it has that one stop,
// and what it made is kept.
func (u ChangeListUseCase) Execute(in ChangeListInput) error {
	chat, err := u.change(in)
	if err != nil {
		return err
	}
	if in.Change == TakeOut {
		workers, err := u.lanes.Workers(in.Project)
		if err != nil {
			return err
		}
		for _, worker := range workers {
			if worker.Item == in.Item && u.shift.On(in.Project, worker.ID) {
				u.shift.End(in.Project, worker.ID)
			}
		}
	}
	if (in.Change == GoOnList || in.Change == PutBack) && !chat.List.Stopped && chat.Trouble.Help != lanes.CarryOn {
		u.calls.Wake(in.Project)
	}
	return nil
}

func (u ChangeListUseCase) change(in ChangeListInput) (lanes.Chat, error) {
	defer u.shift.Hold(in.Project, theList)()
	return u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
		at := c.List.Has(in.Item)
		if at < 0 && in.Item != "" {
			return // it left the list since the page showed it
		}
		say := func(note, tell string) { c.Note(note); c.Tell(tell) }
		switch in.Change {
		case StopList:
			c.List.Stopped = true
			say("You stopped the list", "The user stopped the list. Start nothing more of it. Work that was started is still checked and brought in.")
		case GoOnList:
			c.List.Stopped = false
			say("You had the list go on", "The user has the list go on. See with list what can be done now, and do it.")
		case ClearList:
			c.List = lanes.List{}
			say("You cleared the list", "The user cleared the list. Start nothing more of it.")
		case MoveUp:
			c.List.Up(in.Item)
		case TakeOut:
			c.List.Items[at].Out = true
			say("You took out: "+c.List.Items[at].Title, "The user took item "+lanes.Number(in.Item)+" out of the list. Nobody is to work on it. Go on with the rest.")
		case PutBack:
			c.List.Items[at].Out = false
			say("You put back: "+c.List.Items[at].Title, "The user put item "+lanes.Number(in.Item)+" back on the list. See with list what can be done now.")
		}
	})
}
