package usecases

import (
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// GlimpsedLane is a project's lane as it shows beside those of the others.
type GlimpsedLane struct {
	Project lanes.Project
	Lane    lanes.Lane
	// Workers has those that matter now, as lanes.Current says.
	Workers []lanes.Worker
	Chat    lanes.Glimpse
	Now     lanes.Now
	// Problem is why the lane cannot be read. The others show all the same.
	Problem error
}

// ShowLanesUseCase shows the lanes of many projects at once.
type ShowLanesUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
	calls lanes.Calls
}

// NewShowLanesUseCase returns the use case over kept.
func NewShowLanesUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls) ShowLanesUseCase {
	return ShowLanesUseCase{kept, shift, calls}
}

// Execute reads the lane of each of projects. It counts no sandboxes, which takes a program of
// its own to answer: the page asks this again and again.
//
// ponytail: it reads every worker the projects ever had, about 0.15 s for 12 projects with 30 long
// ones each. Keep what was read until its file changes once somebody has more.
func (u ShowLanesUseCase) Execute(projects []lanes.Project) []GlimpsedLane {
	all := make([]GlimpsedLane, len(projects))
	for i, project := range projects {
		all[i] = u.one(project)
	}
	return all
}

func (u ShowLanesUseCase) one(project lanes.Project) GlimpsedLane {
	shown := GlimpsedLane{Project: project, Now: u.calls.Now(project)}
	var chat lanes.Chat
	var workers []lanes.Worker
	if shown.Lane, shown.Problem = u.lanes.Lane(project); shown.Problem != nil {
		return shown
	}
	if chat, shown.Problem = u.lanes.Chat(project); shown.Problem != nil {
		return shown
	}
	workers, shown.Problem = present(u.lanes, u.shift, project)
	shown.Workers, shown.Chat = lanes.Current(workers, time.Now()), chat.Glimpse()
	return shown
}
