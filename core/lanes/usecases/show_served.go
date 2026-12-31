package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// ShowServedUseCase says whether a project is served, and where.
type ShowServedUseCase struct {
	lanes   lanes.Lanes
	servers lanes.Servers
}

// NewShowServedUseCase returns the use case over servers.
func NewShowServedUseCase(kept lanes.Lanes, servers lanes.Servers) ShowServedUseCase {
	return ShowServedUseCase{kept, servers}
}

// Execute returns the empty Serving when nothing is to be said.
func (u ShowServedUseCase) Execute(project lanes.Project) (lanes.Serving, error) {
	served, err := u.lanes.Served(project)
	if err != nil {
		return lanes.Serving{}, err
	}
	if state, note, on := u.servers.Now(project); on && state != lanes.NotServed {
		serving := lanes.Serving{State: state, Note: note}
		if served.Port != 0 {
			serving.Address = project.Address(served.Port)
		}
		return serving, nil
	}
	if served.Why != "" {
		return lanes.Serving{State: lanes.NotServed, Why: served.Why}, nil
	}
	return lanes.Serving{}, nil
}
