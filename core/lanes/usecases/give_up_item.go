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

// Execute keeps what a worker made for it. It refuses one that a worker is at, and one that is over.
func (u GiveUpItemUseCase) Execute(in GiveUpItemInput) (refusal string, err error) {
	defer u.shift.Hold(in.Project, theList)()
	if in.Why = strings.TrimSpace(in.Why); in.Why == "" {
		return "Say why, and what the item needs.", nil
	}
	_, places, err := placesOf(u.lanes, u.shift, u.backlog, in.Project)
	if err != nil {
		return "", err
	}
	refusal = "This item is not on the list."
	for _, p := range places {
		switch {
		case p.Item != in.Item:
		case p.State == lanes.AtWork:
			refusal = "A worker is at it. Wait until it ended, or stop it first."
		case p.Over():
			refusal = "This item is over for the list already."
		default:
			refusal = ""
		}
	}
	if refusal != "" {
		return refusal, nil
	}
	_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
		if at := c.List.Has(in.Item); at >= 0 {
			c.List.Items[at].Left = lanes.Cut(in.Why, 1000)
			c.Note("Left: " + c.List.Items[at].Title)
		}
	})
	return "", err
}
