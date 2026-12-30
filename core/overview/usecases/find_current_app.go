package usecases

import (
	"time"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// FindCurrentAppUseCase finds the app that already runs for a folder and is no older
// than this program. Unlike FindAppUseCase it stops none.
type FindCurrentAppUseCase struct {
	instances overview.Instances
	records   overview.Records
	usual     string
}

// NewFindCurrentAppUseCase returns the use case over instances and records. Usual is the
// port an app takes when it is free.
func NewFindCurrentAppUseCase(instances overview.Instances, records overview.Records, usual string) FindCurrentAppUseCase {
	return FindCurrentAppUseCase{instances, records, usual}
}

// Execute returns the port of such an app for folder, and when it started: the recorded
// one, or one at the usual port.
func (u FindCurrentAppUseCase) Execute(folder string) (port string, started time.Time, ok bool) {
	for _, port := range overview.Ports(u.records, folder, u.usual) {
		running, ok := u.instances.Find(port)
		if ok && running.Current(folder, u.instances.Built()) {
			return port, running.Started, true
		}
	}
	return "", time.Time{}, false
}
