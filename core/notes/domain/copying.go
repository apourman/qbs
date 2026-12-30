package domain

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// CopyVersion is what one version put at a path.
type CopyVersion struct {
	// In counts the versions, so that those of one time are told apart.
	In       int
	At       time.Time
	Path, ID string
}

// CopyStep is one commit of what is saved elsewhere: the ID that it puts at each path, or "" for
// nothing.
type CopyStep struct {
	In    int
	At    time.Time
	Files map[string]string
}

// Copying is what decides about the notes that one place gets. Files are the ID at each path.
type Copying struct {
	// Now are the notes as they are, since At, and There those that arrived in the place.
	Now, There map[string]string
	At         time.Time
	// Since are the versions since then, the oldest first.
	Since []CopyVersion
	// Here are the paths that the user wants to stay on this computer. One that ends with a slash
	// is a folder with all in it.
	Here []string
	// Found returns what seems to be a key in the content id at path, unless the user said
	// that it is none.
	Found func(path, id string) []Finding
}

// News returns the versions that may matter, whose contents Found is asked about: only those of
// notes that are there now, and not of one that was deleted before it was ever saved.
func (c Copying) News() []CopyVersion {
	news := c.since()
	for path, id := range c.Now {
		if c.There[path] != id {
			news = append(news, CopyVersion{Path: path, ID: id})
		}
	}
	return news
}

// since returns the versions in Since of notes that are there now and may go.
func (c Copying) since() []CopyVersion {
	return slices.DeleteFunc(slices.Clone(c.Since), func(v CopyVersion) bool { return v.ID == "" || c.Now[v.Path] == "" || c.stays(v.Path) })
}

func (c Copying) stays(path string) bool {
	return slices.ContainsFunc(c.Here, func(at string) bool { return StaysBy(at, path) })
}

// StaysBy reports whether at, one of Copying.Here, has the file at path stay here.
func StaysBy(at, path string) bool {
	return at == path || strings.HasSuffix(at, "/") && strings.HasPrefix(path, at)
}

// Steps returns what brings the place up to date, and what is left out.
//
// It ends with the notes that are there now, except those that something was found in and those
// that the user keeps here. Of the versions in between, only those go along that came after the
// last one of the same note that something was found in. So a key that was taken out again is in
// none of them.
func (c Copying) Steps() (steps []CopyStep, left []LeftOut) {
	since := c.since()
	// dirty is the last version of a note that something was found in, by its place in since.
	dirty := map[string]int{}
	for i, v := range since {
		if len(c.Found(v.Path, v.ID)) > 0 {
			dirty[v.Path] = i + 1
		}
	}
	state := maps.Clone(c.There)
	for i, v := range since {
		if i < dirty[v.Path] || state[v.Path] == v.ID || c.There[v.Path] != c.Now[v.Path] && len(c.Found(v.Path, c.Now[v.Path])) > 0 {
			continue
		}
		if last := len(steps) - 1; last < 0 || steps[last].In != v.In {
			steps = append(steps, CopyStep{v.In, v.At, map[string]string{}})
		}
		steps[len(steps)-1].Files[v.Path] = v.ID
		maps.DeleteFunc(state, func(path, _ string) bool { // a file and a folder cannot have one name
			return strings.HasPrefix(path, v.Path+"/") || strings.HasPrefix(v.Path, path+"/")
		})
		state[v.Path] = v.ID
	}
	end := map[string]string{} // what the steps do not come to by themselves
	for _, path := range slices.Sorted(maps.Keys(c.Now)) {
		id := c.Now[path]
		one := LeftOut{Path: path, ID: id, Chosen: c.stays(path)}
		if c.There[path] != id || one.Chosen {
			one.Found = c.Found(path, id)
		}
		if one.Chosen || len(one.Found) > 0 {
			left = append(left, one)
			id = ""
		}
		if state[path] != id {
			end[path] = id
		}
	}
	for path := range state {
		if c.Now[path] == "" {
			end[path] = ""
		}
	}
	if len(end) > 0 {
		if len(steps) == 0 {
			steps = append(steps, CopyStep{0, c.At, map[string]string{}})
		}
		maps.Copy(steps[len(steps)-1].Files, end)
	}
	return steps, left
}
