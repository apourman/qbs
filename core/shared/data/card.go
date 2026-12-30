package data

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Card is what the card in a project's folder of notes says about where things are.
type Card struct {
	// Code is the folder of the project's code, or "".
	Code string
	// NotesHere says that the project's notes are in the card's folder, whatever is
	// beside its code. Cards of projects that were not moved do not say it.
	NotesHere bool
}

// NotesHere is the line of a card that says so.
const NotesHere = "notes: here"

var (
	codeField  = regexp.MustCompile(`(?m)^code:[ \t]*(.+?)[ \t\r]*$`)
	notesField = regexp.MustCompile(`(?m)^notes:[ \t]*(.+?)[ \t\r]*$`)
)

// ReadCard reads the card at path, for the user whose home directory is home. It returns
// whether there is one.
func ReadCard(path, home string) (card Card, ok bool) {
	// Reading anything but a file, such as a pipe, could take forever.
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return card, false
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return card, false
	}
	if field := codeField.FindSubmatch(text); field != nil {
		card.Code = value(string(field[1]))
		if rest, inHome := strings.CutPrefix(card.Code, "~/"); inHome {
			card.Code = filepath.Join(home, filepath.FromSlash(rest))
		}
	}
	field := notesField.FindSubmatch(text)
	card.NotesHere = field != nil && value(string(field[1])) == "here"
	return card, true
}

var (
	singleQuoted = regexp.MustCompile(`^'((?:[^']|'')*)'`)
	comment      = regexp.MustCompile(`(^|[ \t]+)#.*$`)
)

// value returns what a field of a card says, which a person may have written in any of
// YAML's ways on one line: in quotes of either kind, or with a comment after it.
func value(field string) string {
	if quoted, err := strconv.QuotedPrefix(field); err == nil && quoted[0] == '"' {
		if text, err := strconv.Unquote(quoted); err == nil {
			return text
		}
	}
	if quoted := singleQuoted.FindStringSubmatch(field); quoted != nil {
		return strings.ReplaceAll(quoted[1], "''", "'")
	}
	return comment.ReplaceAllString(field, "")
}

// SameFolder reports whether a and b are one folder, which can have several names.
func SameFolder(a, b string) bool {
	one, err := os.Stat(a)
	if err != nil || !one.IsDir() {
		return false
	}
	other, err := os.Stat(b)
	return err == nil && os.SameFile(one, other)
}

// OtherFolder reports whether path is a folder, and not project, which need not be there.
func OtherFolder(path, project string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir() && !SameFolder(path, project)
}
