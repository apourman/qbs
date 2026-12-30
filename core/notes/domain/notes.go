package domain

import shared "github.com/apourman/qbs/core/shared/domain"

// Beside returns what the folder of notes called name may be called beside a project's
// code, the name that counts first. In a repository only one that starts with a dot
// counts, since it may keep code in a directory called specs.
func Beside(name string, repository bool) []string {
	if repository {
		return []string{"." + name}
	}
	return []string{"." + name, name}
}

// Own returns the first of the folders in homes that is the project's, or "": one whose
// card names no other folder there is, since two projects may have one name. another
// reports whether there is such a folder at code.
func Own(homes []Home, another func(code string) bool) string {
	for _, home := range homes {
		if !another(home.Code) {
			return home.Dir
		}
	}
	return ""
}

// Moved reports whether a kind of note of a project with its folder in the notes folder
// belongs there, where there says whether it has that folder yet. Until a project's
// memories are moved, Claude keeps them in a folder of its own.
func Moved(kind string, there bool) bool { return there || kind != shared.Memory }
