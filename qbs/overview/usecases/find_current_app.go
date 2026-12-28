package usecases

import overview "github.com/apourman/qbs/qbs/overview/domain"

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

// Execute returns the port of such an app for folder: the recorded one, or one at the
// usual port.
func (u FindCurrentAppUseCase) Execute(folder string) (port string, ok bool) {
	ports := []string{u.usual}
	if recorded, ok := u.records.Port(folder); ok {
		ports = []string{recorded, u.usual}
	}
	for _, port := range ports {
		running, ok := u.instances.Find(port)
		if ok && running.Folder == folder && !running.Outdated(u.instances.Built()) {
			return port, true
		}
	}
	return "", false
}
