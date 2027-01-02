package data

import (
	"fmt"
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

// What a card says to people about it.
const (
	MeansHere   = "All of the project's notes are here: while `notes` is `here`, qbs looks for none beside its code."
	MeansBeside = "The project's notes are beside its code."
)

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
	return CardIn(text, home, func(parts ...string) string { return filepath.Join(parts...) }), true
}

// CardIn is what the text of a card says, for the user whose home directory is home, where join
// joins paths.
func CardIn(text []byte, home string, join func(parts ...string) string) (card Card) {
	if field := codeField.FindSubmatch(text); field != nil {
		card.Code = value(string(field[1]))
		if rest, inHome := strings.CutPrefix(card.Code, "~/"); inHome {
			card.Code = join(home, rest)
		}
	}
	field := notesField.FindSubmatch(text)
	card.NotesHere = field != nil && value(string(field[1])) == "here"
	return card
}

// PutNotes returns the text of a card, which is "" for a new one, that says that the notes of
// the project whose code is in the folder code are there or, without here, no longer says so.
// The rest of it stays as it is.
func PutNotes(text, code, home string, here bool) string {
	if text == "" && here {
		return fmt.Sprintf("---\nname: %q\ncode: %q\n%s\nsave-online: false\nsave-online-asked: false\n---\n\nqbs made this card. %s\n\n"+
			"Nobody was asked yet whether a backup may save these notes, so they stay on this computer. To let one, change `save-online` to true.\n",
			filepath.Base(code), ShortCode(code, home), NotesHere, MeansHere)
	}
	front, rest := "", text
	if strings.HasPrefix(text, "---\n") || strings.HasPrefix(text, "---\r\n") {
		if end := strings.Index(text, "\n---"); end >= 0 {
			front, rest = text[:end+1], text[end+1:]
		}
	}
	if !here {
		if at := notesField.FindStringIndex(front); at != nil {
			front = front[:at[0]] + strings.TrimPrefix(front[at[1]:], "\n")
		}
		return front + strings.Replace(rest, MeansHere, MeansBeside, 1)
	}
	if front == "" {
		front, rest = "---\n", "---\n\n"+rest
	}
	for _, field := range []struct {
		is   *regexp.Regexp
		line string
	}{{codeField, fmt.Sprintf("code: %q", ShortCode(code, home))}, {notesField, NotesHere}} {
		if at := field.is.FindStringIndex(front); at != nil {
			front = front[:at[0]] + field.line + front[at[1]:]
		} else {
			front += field.line + "\n"
		}
	}
	return front + strings.Replace(rest, MeansBeside, MeansHere, 1)
}

// ShortCode returns the folder code as a card names it, with ~ for the home directory.
func ShortCode(code, home string) string {
	if rest, ok := strings.CutPrefix(code, home+string(filepath.Separator)); ok && home != "" {
		return "~/" + filepath.ToSlash(rest)
	}
	return code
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
