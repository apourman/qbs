package data

import (
	"path/filepath"
	"slices"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
	cards "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// A note folder can be another's than the project's. A link can come with the code, from somebody
// else or an agent, and lead to the notes of a project that is to stay here. Claude's settings
// can name one folder for the memories of all projects. Versions are kept of what is in it all
// the same, and docs/adr/0008-saving-notes.md says what of it is saved elsewhere.

// away returns where those of the folders in found really are that are not the project's own:
// neither in the folder of its code, nor in its folder in the notes folder, nor where Claude
// keeps its memories by itself.
func (h *History) away(found shared.Notes) map[string]string {
	away := map[string]string{}
	if h.owner.Loose {
		return away
	}
	own, memory := []string{h.owner.Folder}, ""
	if h.own != nil {
		var homes []string
		homes, memory = h.own(found)
		own = append(own, homes...)
	}
	claude, unknown := cards.RealPath(filepath.Dir(memory))
	for kind, folder := range found.Folders {
		if !folder.There {
			continue
		}
		real, err := cards.RealPath(folder.Path) // which follows a junction of Windows too
		if err != nil {                          // it cannot be told where it leads
			away[kind] = folder.Path
			continue
		}
		if kind == shared.Memory && memory != "" && unknown == nil && real == filepath.Join(claude, filepath.Base(memory)) {
			continue
		}
		if !slices.ContainsFunc(own, func(at string) bool {
			at, err := cards.RealPath(at)
			below, _ := filepath.Rel(at, real)
			return err == nil && below != "." && filepath.IsLocal(below)
		}) {
			away[kind] = real
		}
	}
	return away
}

// ownOf returns the folders in the notes folders that are of the project whose history it is, and
// where Claude keeps its memories by itself.
func (h *Histories) ownOf(history *History, found shared.Notes) (homes []string, memory string) {
	for _, card := range h.cardsBy(filepath.Base(history.folder), history, found) {
		homes = append(homes, filepath.Dir(card))
	}
	return homes, filepath.Join(h.Disk.sessions(history.folder), "memory")
}

// everForeign returns the kinds of notes that ever were in a folder that was not the project's own
// while versions were kept of them.
func (h *History) everForeign() []string {
	of, _ := repositories(filepath.Dir(h.repository)).owner(filepath.Base(h.repository))
	return strings.FieldsFunc(of.Foreign, func(r rune) bool { return r == ' ' })
}

// rememberForeign has everForeign know of found, before a version is made of what is there.
func (h *History) rememberForeign(found shared.Notes) error {
	ever, away := h.everForeign(), h.away(found)
	n := len(ever)
	for kind := range away {
		if !slices.Contains(ever, kind) {
			ever = append(ever, kind)
		}
	}
	if len(ever) == n {
		return nil
	}
	dir, name := repositories(filepath.Dir(h.repository)), filepath.Base(h.repository)
	of, _ := dir.owner(name)
	slices.Sort(ever)
	of.Foreign = strings.Join(ever, " ")
	return dir.setOwner(name, of)
}

// onlyOnDisk leaves out of now, the ID at each path, those of which is true whose file is not
// there with just that content.
func (h *History) onlyOnDisk(now map[string]string, of func(path string) bool) error {
	var paths []string
	for path := range now {
		if of(path) {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	there, err := h.look(paths...)
	defer there.close()
	if err != nil {
		return err
	}
	for _, path := range paths {
		if there.files[path] != nil {
			if content, err := there.read(path); err == nil && notes.PastID(content) == now[path] {
				continue
			}
		}
		delete(now, path)
	}
	return nil
}
