package presentation_test

import (
	"net/http"

	lanespage "github.com/apourman/qbs/app/lanes/presentation"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// noLanes is what the page needs of lanes where there is no project.
type noLanes struct{}

func (noLanes) Execute([]lanes.Project) []workers.GlimpsedLane { return nil }

// alone is a qbs that has its folder to itself.
type alone struct{}

func (alone) Execute(string) bool { return false }

type usualAtOnce struct{}

func (usualAtOnce) Execute() (int, error) { return lanes.UsualAtOnce, nil }

func (n noLanes) Handler() http.Handler {
	return lanespage.Lanes{List: func() ([]lanes.Project, error) { return nil, nil }, ShowLanes: n, ShowAtOnce: usualAtOnce{}, LookForOthers: alone{}}.Handler()
}
