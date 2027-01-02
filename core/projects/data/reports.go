package data

import "sync"

// Reports remembers, while qbs runs, what the saving of a project's code does now, and why the last
// try failed.
type Reports struct{ whys, doings sync.Map }

// Report keeps why for the project in dir, and forgets it when why is "".
func (r *Reports) Report(dir, why string) { remember(&r.whys, dir, why) }

// Why returns it, or "".
func (r *Reports) Why(dir string) string { return remembered(&r.whys, dir) }

// SetDoing keeps doing for the project in dir, and forgets it when doing is "".
func (r *Reports) SetDoing(dir, doing string) { remember(&r.doings, dir, doing) }

// Doing returns it, or "".
func (r *Reports) Doing(dir string) string { return remembered(&r.doings, dir) }

func remember(said *sync.Map, dir, words string) {
	if words == "" {
		said.Delete(dir)
		return
	}
	said.Store(dir, words)
}

func remembered(said *sync.Map, dir string) string {
	words, _ := said.Load(dir)
	is, _ := words.(string)
	return is
}
