package usecases

import lanes "github.com/apourman/qbs/core/lanes/domain"

// StopServingInput names the project to stop, or says that qbs closes.
type StopServingInput struct {
	Project lanes.Project
	// Closing stops all of them, as qbs does when it ends.
	Closing bool
}

// StopServingUseCase stops what runs at a project's address.
type StopServingUseCase struct {
	lanes   lanes.Lanes
	servers lanes.Servers
}

// NewStopServingUseCase returns the use case over servers.
func NewStopServingUseCase(kept lanes.Lanes, servers lanes.Servers) StopServingUseCase {
	return StopServingUseCase{kept, servers}
}

// Execute returns when nothing of it runs any more. It also puts away why it did not start.
func (u StopServingUseCase) Execute(in StopServingInput) error {
	if in.Closing {
		u.servers.Close()
		return nil
	}
	u.servers.End(in.Project)
	served, err := u.lanes.Served(in.Project)
	if err != nil || served.Why == "" {
		return err
	}
	served.Why = ""
	return u.lanes.SaveServed(in.Project, served)
}
