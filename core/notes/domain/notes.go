package domain

import (
	"slices"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Beside returns what the folder of notes called name may be called beside a project's
// code, the name that counts first. In a repository only one that starts with a dot
// counts, since it may keep code in a directory called specs.
func Beside(name string, repository bool) []string {
	if repository {
		return []string{"." + name}
	}
	return []string{"." + name, name}
}

// Settled returns the first of the folders in homes whose card says that the project's notes
// are there, or "". The card must name the project's own folder, which same reports, since a
// project of the same name may have its notes beside its code.
func Settled(homes []Home, same func(code string) bool) string {
	return first(homes, func(home Home) bool { return home.NotesHere && same(home.Code) })
}

// Own returns the first of the folders in homes that is the project's, or "": one whose
// card names no other folder there is, since two projects may have one name. another
// reports whether there is such a folder at code.
func Own(homes []Home, another func(code string) bool) string {
	return first(homes, func(home Home) bool { return !another(home.Code) })
}

// first returns the folder of the first of homes that is one, or "".
func first(homes []Home, is func(Home) bool) string {
	if i := slices.IndexFunc(homes, is); i >= 0 {
		return homes[i].Dir
	}
	return ""
}

// Moved reports whether a kind of note of a project with its folder in the notes folder
// belongs there, where there says whether it has that folder yet. Until a project's
// memories are moved, Claude keeps them in a folder of its own.
func Moved(kind string, there bool) bool { return there || kind != shared.Memory }
