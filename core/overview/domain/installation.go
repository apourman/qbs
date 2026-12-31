package domain

import (
	"slices"
	"strings"
)

// Icon is what the qbs icon of the Windows Start menu starts.
type Icon struct{ Target, Arguments string }

// Distribution returns the WSL distribution whose qbs the icon opens, or "" when it opens
// none. An icon from WSL starts wslg.exe, or the window, which it tells the distribution
// before the two paths. Beside qbs on Windows the window gets a path in quotes alone.
func (i Icon) Distribution() string {
	words := strings.Fields(i.Arguments)
	switch program := i.program(); {
	case len(words) < 2:
	case program == "wslg.exe" && words[0] == "-d":
		return words[1]
	case program == "qbs-window.exe" && !strings.HasPrefix(words[0], `"`):
		return words[0]
	}
	return ""
}

// OpensWindows reports whether the icon opens a qbs on Windows itself: its window, which
// gets a folder in quotes, or qbs.exe.
func (i Icon) OpensWindows() bool {
	program := i.program()
	return program == "qbs.exe" || program == "qbs-window.exe" && strings.HasPrefix(i.Arguments, `"`)
}

// Projects returns the folder of projects that an icon of a qbs on Windows opens, or "". It
// is the last of the words in quotes, without the backslashes that guard its end.
func (i Icon) Projects() string {
	words := strings.Split(i.Arguments, `"`)
	if !i.OpensWindows() || len(words) < 3 {
		return ""
	}
	folder := words[len(words)-2]
	ends := len(folder) - len(strings.TrimRight(folder, `\`))
	return folder[:len(folder)-ends/2]
}

// program is the file name of what the icon starts, in small letters.
func (i Icon) program() string {
	return strings.ToLower(i.Target[strings.LastIndex(i.Target, `\`)+1:])
}

// Starts reports whether the icon starts a program in folder.
func (i Icon) Starts(folder string) bool {
	return strings.HasPrefix(strings.ToLower(i.Target), strings.ToLower(folder)+`\`)
}

// SearchPath is where Windows looks for a program that is named without a folder, as it
// keeps a user's PATH: folders with a semicolon between them.
type SearchPath string

// Has reports whether folder is one of them.
func (p SearchPath) Has(folder string) bool {
	return slices.ContainsFunc(strings.Split(string(p), ";"), func(one string) bool { return sameFolder(one, folder) })
}

// With returns the list with folder at its end, unless it is in it.
func (p SearchPath) With(folder string) SearchPath {
	switch {
	case p.Has(folder):
		return p
	case p == "":
		return SearchPath(folder)
	case strings.HasSuffix(string(p), ";"):
		return p + SearchPath(folder+";")
	}
	return p + SearchPath(";"+folder)
}

// Without returns the list without folder, and otherwise as it was, so that taking away
// what With added gives the list from before.
func (p SearchPath) Without(folder string) SearchPath {
	kept := slices.DeleteFunc(strings.Split(string(p), ";"), func(one string) bool { return sameFolder(one, folder) })
	return SearchPath(strings.Join(kept, ";"))
}

// sameFolder compares two folders of Windows, which takes no notice of capitals.
func sameFolder(one, other string) bool {
	return strings.EqualFold(strings.TrimRight(one, `\`), strings.TrimRight(other, `\`))
}

// Installation is qbs as it is installed on Windows for one user: a folder of their own with
// the program and its window, an entry on their PATH and an icon in their Start menu.
type Installation interface {
	// Find returns the folder, and whether anything is installed there or on the PATH.
	Find() (folder string, installed bool, err error)
	// Icon returns the qbs icon of the Start menu, or false when there is none.
	Icon() (Icon, bool, error)
	// Put copies this program into the folder, and adds the folder to the user's PATH.
	Put() (folder string, err error)
	// PutWindow installs qbs's own window of release version beside it.
	PutWindow(program []byte, version string) error
	// AddWindowIcon points the icon at the window, to show the folder of projects.
	AddWindowIcon(projects string) error
	// AddBrowserIcon points the icon at the installed qbs, which it runs with args.
	AddBrowserIcon(args ...string) error
	// PutLinux puts the qbs for Linux of release version beside it, from that release's
	// archive, for the workers.
	PutLinux(archive []byte, version string) error
	// Open starts the installed qbs on the folder of projects, in its window when that is
	// installed.
	Open(projects string) error
	// Notes returns the folder of the user's notes.
	Notes() string
	// Remove closes qbs and its window, and takes away the folder, the PATH entry, what the
	// window kept and the settings of qbs, but no project or note. It takes the icon too
	// when icon says so.
	Remove(icon bool) error
}

// UserInstallation is qbs as it is installed on Linux for one user: the program where their
// own programs are, its licences and an icon in the menu of their desktop.
type UserInstallation interface {
	// Find returns where the program goes, and whether qbs was installed there.
	Find() (program string, installed bool, err error)
	// Projects returns the folder of projects that the icon opens, or "".
	Projects() (string, error)
	// Put copies this program there, with the licences, and reports whether a terminal
	// finds it by its name.
	Put() (onPath bool, err error)
	// AddIcon adds the icon, which opens the folder of projects with the installed qbs.
	AddIcon(projects string) error
	// Open starts the installed qbs as its icon does. It reports false where there is no
	// desktop to show it.
	Open(projects string) (bool, error)
	// Notes returns the folder of the user's notes.
	Notes() string
	// Remove stops the installed qbs and takes away it, its licences, its icon and the
	// settings of qbs, but no project or note.
	Remove() error
}
