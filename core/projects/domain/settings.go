package domain

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// CodeHome is where the user wants the code of new projects to live.
type CodeHome string

const (
	// OnGitHub is the user's GitHub account.
	OnGitHub CodeHome = "github"
	// OnServer is the user's own Forgejo, which can keep a copy on GitHub.
	OnServer CodeHome = "server"
	// WithQbs is the Forgejo that comes with qbs. A project in it is OnServer like any other in
	// a Forgejo, once qbs has that one running.
	WithQbs CodeHome = "qbs"
	// OnlyHere is this computer and nowhere else.
	OnlyHere CodeHome = "here"
)

// ChoiceRefusal says why h cannot be chosen in Setup, or "".
func (h CodeHome) ChoiceRefusal() string {
	if h == WithQbs {
		return ""
	}
	return h.Refusal()
}

// Refusal says why no project's code can live in h, or "".
func (h CodeHome) Refusal() string {
	switch h {
	case OnGitHub, OnServer, OnlyHere:
		return ""
	}
	return "Choose GitHub, your own server, or only this computer."
}

// UsualCodeHome is where code goes until the user chooses: their server when they have
// one, otherwise the Forgejo that comes with qbs, and GitHub where this computer cannot run
// that.
func UsualCodeHome(hasServer, canRunOwn bool) CodeHome {
	switch {
	case hasServer:
		return OnServer
	case canRunOwn:
		return WithQbs
	}
	return OnGitHub
}

// UsualNotes is the notes folder until the user chooses one: vault for those who have
// one. Their own folder comes first, so that a vault made later takes no notes from it.
func UsualNotes(own, vault string, hasOwn, hasVault bool) string {
	if hasVault && !hasOwn {
		return vault
	}
	return own
}

// FirstStart is how far somebody new is with setting qbs up, or "" before they pressed anything.
type FirstStart string

const (
	// Begun says that qbs may get what it needs, and Over that nobody has to be led any more.
	Begun FirstStart = "begun"
	Over  FirstStart = "over"
)

// Refusal says why f cannot be kept, or "".
func (f FirstStart) Refusal() string {
	if f == Begun || f == Over {
		return ""
	}
	return "The first start has either begun or is over."
}

// Settings is what the user chose on the Setup page.
type Settings struct {
	// Code is "" until the user has chosen.
	Code CodeHome
	// Notes is the folder that gets a folder of notes for each new project.
	Notes string
	// EarlierNotes are the notes folders the user has moved from. What is in them stays
	// there, so how their backup does still matters.
	EarlierNotes []string
	// NoGitHub says that qbs may not use GitHub, though other programs may be signed in.
	NoGitHub   bool
	FirstStart FirstStart
}

// Started returns how far the first start is. Who chose something before there was one needs none.
func (s Settings) Started() FirstStart {
	if s.FirstStart == "" && s.Code != "" {
		return Over
	}
	return s.FirstStart
}

// WithNotes returns s with path as the notes folder, and the one it leaves among the
// earlier ones, which hold each folder once and never the current one.
func (s Settings) WithNotes(path string) Settings {
	left := append(slices.Clone(s.EarlierNotes), s.Notes)
	s.Notes, s.EarlierNotes = filepath.Clean(path), nil
	for _, folder := range left {
		if folder == "" {
			continue
		}
		if folder = filepath.Clean(folder); folder != s.Notes && !slices.Contains(s.EarlierNotes, folder) {
			s.EarlierNotes = append(s.EarlierNotes, folder)
		}
	}
	return s
}

// SettingsStore keeps the settings.
type SettingsStore interface {
	// Settings returns them, with the usual folder as Notes until the user has
	// chosen one.
	Settings() (Settings, error)
	Save(Settings) error
}

// NotesRefusal says why path cannot be the notes folder of a computer whose code
// folders are in code, or "" when it can.
func NotesRefusal(path, code string) string {
	switch {
	case !filepath.IsAbs(path) || strings.ContainsFunc(path, unicode.IsControl):
		start := "/"
		if filepath.Separator == '\\' {
			start = `a drive, such as C:\`
		}
		return "Write the whole path of the folder, starting with ~ or " + start + "."
	case filepath.Clean(path) == filepath.Clean(code):
		return "Your code folders are in that folder. Choose another one for your notes."
	}
	return ""
}

// Author is who Git says made a change.
type Author struct{ Name, Email string }

// Tidy returns a without stray spaces.
func (a Author) Tidy() Author {
	return Author{strings.Join(strings.Fields(a.Name), " "), strings.TrimSpace(a.Email)}
}

// Refusal says what is wrong with a, or "". Git drops signs like < from a name, and
// makes no change for one that has nothing else.
func (a Author) Refusal() string {
	odd := func(r rune) bool { return r == '<' || r == '>' || unicode.IsControl(r) }
	user, host, _ := strings.Cut(a.Email, "@")
	switch {
	case !strings.ContainsFunc(a.Name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) || strings.ContainsFunc(a.Name, odd):
		return "Write a name with at least one letter or number, and without < or >."
	case user == "" || host == "" || strings.ContainsFunc(a.Email, func(r rune) bool { return odd(r) || unicode.IsSpace(r) }):
		return "Write an email address, such as sam@example.com."
	}
	return ""
}

// ToSave returns what of a to write to the user's own Git settings, where folder is what
// a new project takes from a setting made for the code folder. Saving would not change
// that: a part that keeps it is left out, and one that does not is refused.
func (a Author) ToSave(folder Author) (save Author, refusal string) {
	folder = folder.Tidy()
	if folder.Name != "" && a.Name != folder.Name || folder.Email != "" && a.Email != folder.Email {
		return Author{}, "A setting made for your code folder gives new projects their name or email. qbs does not change it, so change it where it is set."
	}
	if folder.Name == "" {
		save.Name = a.Name
	}
	if folder.Email == "" {
		save.Email = a.Email
	}
	return save, ""
}
