package usecases

import (
	"strings"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// GiveUpItemInput says which item of its list a chat leaves, and why.
type GiveUpItemInput struct {
	Project   lanes.Project
	Item, Why string
}

// GiveUpItemUseCase has a project's chat end an item of its list that it cannot have built.
type GiveUpItemUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	backlog lanes.Backlog
}

// NewGiveUpItemUseCase returns the use case over kept, for the project that backlog is of.
func NewGiveUpItemUseCase(kept lanes.Lanes, shift lanes.Shift, backlog lanes.Backlog) GiveUpItemUseCase {
	return GiveUpItemUseCase{kept, shift, backlog}
}

// Execute keeps what a worker made for it.
func (u GiveUpItemUseCase) Execute(in GiveUpItemInput) (refusal string, err error) {
	defer u.shift.Hold(in.Project, theList)()
	if in.Why = strings.TrimSpace(in.Why); in.Why == "" {
		return "Say why, and what the item needs.", nil
	}
	list, places, err := placesOf(u.lanes, u.shift, u.backlog, in.Project)
	if err != nil {
		return "", err
	}
	if refusal = list.LeaveRefusal(places, in.Item); refusal != "" {
		return refusal, nil
	}
	// Nobody is to answer a question about an item that is left.
	if w := places[list.Has(in.Item)].Worker; w.State == lanes.Asking {
		if _, err = u.lanes.Update(in.Project, w.ID, func(w *lanes.Worker) bool { w.Leave(); return true }); err != nil {
			return "", err
		}
	}
	_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
		if at := c.List.Has(in.Item); at >= 0 {
			c.List.Items[at].Left = lanes.Cut(in.Why, 1000)
			c.Note("Left: " + c.List.Items[at].Title)
		}
	})
	return "", err
}
