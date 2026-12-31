package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// ShownList is the list that a chat works through, as it is now.
type ShownList struct {
	Stopped bool
	// Idle says that something can go on and no worker is at any of it.
	Idle bool
	// Refusal is why the project gets no workers, or "".
	Refusal string
	Places  []lanes.Place
}

// ShowListUseCase shows which items of the backlog a project's chat works through, and how each is
// coming on.
type ShowListUseCase struct {
	lanes   lanes.Lanes
	shift   lanes.Shift
	backlog lanes.Backlog
}

// NewShowListUseCase returns the use case over kept, for the project that backlog is of.
func NewShowListUseCase(kept lanes.Lanes, shift lanes.Shift, backlog lanes.Backlog) ShowListUseCase {
	return ShowListUseCase{kept, shift, backlog}
}

// Execute reads the backlog only where there is a list.
//
// ponytail: that is every item, each second while the page is open. Keep them until a file changes
// once somebody with thousands notices.
func (u ShowListUseCase) Execute(project lanes.Project) (ShownList, error) {
	list, places, err := placesOf(u.lanes, u.shift, u.backlog, project)
	if err != nil || len(places) == 0 {
		return ShownList{}, err
	}
	lane, err := u.lanes.Lane(project)
	return ShownList{list.Stopped, lane.Missing == "" && list.StandsStill(places), lane.Refusal(), places}, err
}

// theList is held, as a worker is, by whoever changes the list or starts something of it.
const theList = "list"

// placesOf returns the list of project, and its items as they are now.
func placesOf(kept lanes.Lanes, shift lanes.Shift, backlog lanes.Backlog, project lanes.Project) (lanes.List, []lanes.Place, error) {
	chat, err := kept.Chat(project)
	if err != nil || len(chat.List.Items) == 0 {
		return chat.List, nil, err
	}
	workers, err := present(kept, shift, project)
	if err != nil {
		return chat.List, nil, err
	}
	items, err := backlog.Standings()
	if err != nil {
		return chat.List, nil, err
	}
	return chat.List, chat.List.Places(items, workers), nil
}
