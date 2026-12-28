package domain

import (
	"path/filepath"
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
	// OnlyHere is this computer and nowhere else.
	OnlyHere CodeHome = "here"
)

// Refusal says why h cannot be chosen, or "".
func (h CodeHome) Refusal() string {
	switch h {
	case OnGitHub, OnServer, OnlyHere:
		return ""
	}
	return "Choose GitHub, your own server, or only this computer."
}

// UsualCodeHome is where code goes until the user chooses: their server when they have
// one, and otherwise GitHub.
func UsualCodeHome(hasServer bool) CodeHome {
	if hasServer {
		return OnServer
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

// Settings is what the user chose on the Setup page.
type Settings struct {
	// Code is "" until the user has chosen.
	Code CodeHome
	// Notes is the folder that gets a folder of notes for each new project.
	Notes string
	// NoGitHub says that qbs may not use GitHub, though other programs may be signed in.
	NoGitHub bool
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
		return "Write the whole path of the folder, starting with ~ or /."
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

// ToSave returns what of a to write to the user's own Git settings, where here is what a
// new project gets now, and elsewhere what Git has outside any repository. Where the two
// differ, a setting made for the code folder answers, which saving would not change: a
// part that keeps it is left out, and one that does not is refused.
func (a Author) ToSave(here, elsewhere Author) (save Author, refusal string) {
	here, elsewhere = here.Tidy(), elsewhere.Tidy()
	ownName := here.Name != "" && here.Name != elsewhere.Name
	ownEmail := here.Email != "" && here.Email != elsewhere.Email
	if ownName && a.Name != here.Name || ownEmail && a.Email != here.Email {
		return Author{}, "A setting made for your code folder gives new projects their name or email. qbs does not change it, so change it where it is set."
	}
	if !ownName {
		save.Name = a.Name
	}
	if !ownEmail {
		save.Email = a.Email
	}
	return save, ""
}
