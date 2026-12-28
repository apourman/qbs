package usecases

import overview "github.com/apourman/qbs/qbs/overview/domain"

// RecordAppUseCase records where the app for a folder listens, for the next start.
type RecordAppUseCase struct {
	instances overview.Instances
	records   overview.Records
}

// NewRecordAppUseCase returns the use case over instances and records.
func NewRecordAppUseCase(instances overview.Instances, records overview.Records) RecordAppUseCase {
	return RecordAppUseCase{instances, records}
}

// RecordAppInput is the folder an app serves, with its links resolved, and its port.
type RecordAppInput struct{ Folder, Port string }

// Execute records that this app serves the folder at the port. When the recorded one still runs
// and is not from before an update, that one stays recorded.
func (u RecordAppUseCase) Execute(in RecordAppInput) error {
	folder, port := in.Folder, in.Port
	if recorded, ok := u.records.Port(folder); ok && recorded != port {
		running, ok := u.instances.Find(recorded)
		if ok && running.Folder == folder && !running.Outdated(u.instances.Built()) {
			return nil
		}
	}
	return u.records.Save(folder, port)
}
