package data

import "io/fs"

// Images reads the items' images in Dir, a project's .backlog: items/assets/<name>. One
// there may be a link to elsewhere in Dir.
type Images struct{ Dir string }

// Open implements backlog.Images.
func (i Images) Open(name string) (fs.File, error) {
	// Sub fails only on a path that is not valid, which this one is.
	images, _ := fs.Sub(Files{i.Dir}, "items/assets")
	return images.Open(name)
}
