package domain

import "time"

// Release is a version of a project that went out, which its Git repository has a tag for.
type Release struct {
	Name string
	At   time.Time
	// About is what the tag itself says, or "".
	About string
}

// Releases reads the releases of a project.
type Releases interface {
	// Releases returns those of project, the newest first, or none when it has no Git repository.
	Releases(project Project) ([]Release, error)
}
