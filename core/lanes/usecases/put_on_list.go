package usecases

import (
	"slices"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// PutOnListInput is what a chat makes of its list.
type PutOnListInput struct {
	Project lanes.Project
	// Items come in this order, before those on the list that did not begin. Their titles are the
	// backlog's.
	Items []lanes.Listed
	// Stop says that the user told the chat to stop the list.
	Stop bool
}

// PutOnListUseCase has a project's chat put items of the backlog on the list that it works through.
type PutOnListUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	backlog lanes.Backlog
}

// NewPutOnListUseCase returns the use case over kept, for the project that backlog is of.
func NewPutOnListUseCase(kept lanes.Lanes, shift lanes.Shift, backlog lanes.Backlog) PutOnListUseCase {
	return PutOnListUseCase{kept, shift, backlog}
}

// Execute starts nothing. It refuses all of the items when one of them cannot be worked on.
func (u PutOnListUseCase) Execute(in PutOnListInput) (refusal string, err error) {
	defer u.shift.Hold(in.Project, theList)()
	lane, err := u.lanes.Lane(in.Project)
	if err != nil {
		return "", err
	}
	if refusal = lane.Refusal(); refusal != "" && len(in.Items) > 0 {
		return refusal, nil
	}
	items, err := u.backlog.Standings()
	if err != nil {
		return "", err
	}
	var put []lanes.Listed
	for _, one := range in.Items {
		if refusal = items[one.Item].Refusal(); refusal != "" {
			return "Nothing is put on the list, because of item " + lanes.Number(one.Item) + ". " + refusal, nil
		}
		if !slices.ContainsFunc(put, func(other lanes.Listed) bool { return other.Item == one.Item }) {
			put = append(put, lanes.Listed{Item: one.Item, Title: items[one.Item].Title, Touches: one.Touches})
		}
	}
	_, places, err := placesOf(u.lanes, u.shift, u.backlog, in.Project)
	if err != nil {
		return "", err
	}
	_, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
		if len(put) > 0 {
			c.List.Put(put, places)
		}
		c.List.Stopped = c.List.Stopped || in.Stop
	})
	return "", err
}
