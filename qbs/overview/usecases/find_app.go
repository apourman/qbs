package usecases

import overview "github.com/apourman/qbs/qbs/overview/domain"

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

// Execute returns the port of an app for folder: the recorded one, or one at the usual
// port. It stops one from before an update, so that the new one can take its place.
func (u FindAppUseCase) Execute(folder string) (port string, ok bool) {
	ports := []string{u.usual}
	if recorded, ok := u.records.Port(folder); ok && recorded != u.usual {
		ports = []string{recorded, u.usual}
	}
	for _, port := range ports {
		running, ok := u.instances.Find(port)
		if !ok || running.Folder != folder {
			continue
		}
		// One that does not stop still shows the right projects.
		if !running.Outdated(u.instances.Built()) || u.instances.Stop(port) != nil {
			return port, true
		}
	}
	return "", false
}
