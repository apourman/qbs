package data

import "sync"

// Reports remembers, while qbs runs, why the last try to save a project's code failed.
type Reports struct{ whys sync.Map }

// Report keeps why for the project in dir, and forgets it when why is "".
func (r *Reports) Report(dir, why string) {
	if why == "" {
		r.whys.Delete(dir)
		return
	}
	r.whys.Store(dir, why)
}

// Why returns it, or "".
func (r *Reports) Why(dir string) string {
	why, _ := r.whys.Load(dir)
	said, _ := why.(string)
	return said
}
