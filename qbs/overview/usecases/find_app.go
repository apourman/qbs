package usecases

import overview "github.com/apourman/qbs/qbs/overview/domain"

// FindApp looks for an app to use again instead of starting another.
type FindApp interface{ Execute(folder string) bool }

// FindAppUseCase finds the app that already runs for a folder.
type FindAppUseCase struct{ instance overview.Instance }

// NewFindAppUseCase returns the use case over instance.
func NewFindAppUseCase(instance overview.Instance) FindAppUseCase { return FindAppUseCase{instance} }

// Execute reports whether an app for folder runs at the usual address. It stops
// one from before an update, so that the new one can take its place.
func (u FindAppUseCase) Execute(folder string) bool {
	running, ok := u.instance.Find()
	if !ok || running.Folder != folder {
		return false
	}
	// One that does not stop still shows the right projects.
	return !running.Outdated(u.instance.Built()) || u.instance.Stop() != nil
}
