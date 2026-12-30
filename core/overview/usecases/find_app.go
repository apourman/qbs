package usecases

import (
	"time"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// FindAppUseCase finds the app that already runs for a folder.
type FindAppUseCase struct {
	instances overview.Instances
	records   overview.Records
	usual     string
}

// NewFindAppUseCase returns the use case over instances and records. Usual is the port
// an app takes when it is free.
func NewFindAppUseCase(instances overview.Instances, records overview.Records, usual string) FindAppUseCase {
	return FindAppUseCase{instances, records, usual}
}

// Execute returns the port of an app for folder, and when it started: the recorded one,
// or one at the usual port. It stops one from before an update, so that the new one can take its
// place, but not while that one is at the update itself: it starts the new one when it is done.
func (u FindAppUseCase) Execute(folder string) (port string, started time.Time, ok bool) {
	for _, port := range overview.Ports(u.records, folder, u.usual) {
		running, ok := u.instances.Find(port)
		if !ok || running.Folder != folder {
			continue
		}
		// One that does not stop still shows the right projects.
		if !running.Outdated(u.instances.Built()) || running.Updating || u.instances.Stop(port) != nil {
			return port, running.Started, true
		}
	}
	return "", time.Time{}, false
}
