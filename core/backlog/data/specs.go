package data

import (
	"io/fs"
	"strings"
)

// Specs reads the specs in Dir, a project's .specs: <area>/spec.md.
type Specs struct{ Dir string }

// List implements backlog.Specs.
func (s Specs) List() []string {
	files := Files{s.Dir}
	found, _ := fs.Glob(files, "*/spec.md")
	areas := []string{}
	for _, f := range found {
		if _, err := fs.Stat(files, f); err != nil {
			continue // a link out of specs, which would not open
		}
		area, _, _ := strings.Cut(f, "/")
		areas = append(areas, area)
	}
	return areas
}

// Open implements backlog.Specs.
func (s Specs) Open(area string) (fs.File, error) {
	return Files{s.Dir}.Open(area + "/spec.md")
}
