package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Refusal is why a note was not opened, saved, made, renamed or deleted, for people to
// read, or "".
type Refusal string

const (
	Missing Refusal = "This note is not there any more."
	Changed Refusal = "This note changed since you opened it."
	Taken   Refusal = "There is already a note with that name."
	NoTitle Refusal = "Give the note a title."
	BadName Refusal = `This name does not work. Leave out \ : * ? " < > | and names that begin or end with a dot or a space.`
	NoKind  Refusal = "Choose what kind of note it is."
	NotText Refusal = "This file is not plain text, so qbs does not change it."
	Linked  Refusal = "This note is a link to another file, so qbs does not change it."
	TooBig  Refusal = "This is over 4 MB, which is more than qbs reads of a note."
	// InProject says that a loose note was to go into a project's folder by its name.
	InProject Refusal = "That folder is a project's. Use Move to a project."
)

var (
	// ErrChanged says that a note is not what it was expected to be.
	ErrChanged = errors.New("the note changed")
	// ErrLinked says that there is a link, or something else that is no file of its own.
	ErrLinked = errors.New("the note is a link")
	// ErrInProject says that a loose note would be in a project's folder.
	ErrInProject = errors.New("the folder is a project's")
)

// Files are the notes of one project. A path is as people see it, without a leading dot:
// specs/auth/spec.md. None leads outside its note folder, not through a link below that
// folder either. The folder itself may be a link.
type Files interface {
	// Read returns what the note at path holds. It fails with an error matching
	// fs.ErrNotExist or ErrLinked.
	Read(path string) ([]byte, error)
	// Write makes content the note at path if that still has the version, or if there is
	// none and version is "". Otherwise it fails with ErrChanged and changes nothing.
	Write(path string, content []byte, version string) error
	// Move gives the note at from the path to, in the same note folder. It fails with an
	// error matching fs.ErrExist when something is there.
	Move(from, to string) error
	// Delete deletes the note at path if it still has the version. Otherwise it fails
	// with ErrChanged.
	Delete(path, version string) error
}

// Version tells one content of a note from another.
func Version(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// Writable reports whether path can name a note that qbs changes: Markdown in one of the
// note folders of a project, or of no project. Backlog items have a page of their own.
func Writable(path string) bool {
	folder, rest, _ := strings.Cut(path, "/")
	if folder == Loose {
		return IsLoose(rest) && strings.HasSuffix(rest, ".md")
	}
	return fs.ValidPath(path) && folder != "backlog" && (folder == shared.Memory || slices.Contains(shared.NoteFolders, folder)) &&
		strings.HasSuffix(path, ".md") && !slices.Contains(shared.NoteLists, path)
}

const mark = "\ufeff" // Some Windows editors start a file with it.

// ends makes every way to end a line one.
var ends = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// Shown returns what a person changes of a note's content, with lines that end in \n, or
// false when it is no text.
func Shown(content []byte) (string, bool) {
	return ends.Replace(strings.TrimPrefix(string(content), mark)), utf8.Valid(content)
}

// Written returns the content for text, written the way the note's content was before.
func Written(was []byte, text string) []byte {
	text = ends.Replace(text)
	if windows := bytes.Count(was, []byte("\r\n")); windows*2 > bytes.Count(was, []byte("\n")) {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if bytes.HasPrefix(was, []byte(mark)) {
		text = mark + text
	}
	return []byte(text)
}

// New returns the path and the first text of a note called title. The folder is specs or
// research of a project, or Loose for a note of no project, which has no area. A spec is
// alone in the directory of its area, which may be named after it.
func New(folder, area, title string) (path, text string, refusal Refusal) {
	title = strings.Join(strings.Fields(title), " ")
	name, area := slug(title), slug(area)
	switch {
	case title == "":
		return "", "", NoTitle
	case folder == "specs" && area != "":
		path = "specs/" + area + "/spec.md"
	case folder == "specs":
		path = "specs/" + name + "/spec.md"
	case folder == "research" && area != "":
		path = "research/" + area + "/" + name + ".md"
	case folder == "research":
		path = "research/" + name + ".md"
	case folder == Loose:
		path = Loose + "/" + shared.LooseFolder + "/" + name + ".md"
	default:
		return "", "", NoKind
	}
	if !Nameable(path) {
		return "", "", BadName
	}
	return path, "# " + title + "\n\n", ""
}

// Renamed returns the path of the note at path once it is called name, which is what comes
// after its note folder, without .md: auth/spec.
func Renamed(path, name string) (string, Refusal) {
	folder, _, _ := strings.Cut(path, "/")
	to := folder + "/" + strings.TrimSuffix(strings.TrimSpace(name), ".md") + ".md"
	if !Nameable(to) {
		return "", BadName
	}
	return to, ""
}

const longest = 60 // letters in a name made from a title

// slug makes text a name of lowercase words with dashes between them.
func slug(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) })
	name := []rune(strings.Join(words, "-"))
	return strings.Trim(string(name[:min(len(name), longest)]), "-")
}

// reserved are names that Windows keeps for devices, whatever comes after a dot.
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])(\.|$)`)

// Nameable reports whether path can name a new note on Windows and Linux, one that the
// pages will show.
func Nameable(path string) bool {
	if !Writable(path) {
		return false
	}
	for _, part := range strings.Split(strings.TrimSuffix(path, ".md"), "/") {
		if part == "" || len(part) > 200 || strings.Trim(part, ". ") != part || strings.ContainsAny(part, `\:*?"<>|`) ||
			strings.ContainsFunc(part, unicode.IsControl) || reserved.MatchString(part) || slices.Contains(shared.BuildOutput, part) {
			return false
		}
	}
	return true
}
