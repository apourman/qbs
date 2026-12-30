package domain

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	shared "github.com/apourman/qbs/core/shared/domain"
)

const (
	TooBigToKeep Refusal = "This file is too big for qbs to keep versions of it."
	NoSuchPast   Refusal = "qbs does not have this version."
	PastNotText  Refusal = "This is not text, so there is nothing to read here. It can still be brought back."
	NotKeptNow   Refusal = "The note as it is now is too big for qbs to keep, so qbs does not replace it. Move it away first."
	ChangedNow   Refusal = "This note changed just now. Try again."
	NoFolder     Refusal = "The notes folder is not there. If it is on a disk that is not connected, connect it."
	NoWayBack    Refusal = "The folder of this note is a project's now, so qbs does not put it back there."
)

// ErrTooBig says that a file is too big to keep a version of it.
var ErrTooBig = errors.New("the file is too big to keep versions of it")

// ErrNoFolder says that the notes folder is not there, so nothing can be written in it.
var ErrNoFolder = errors.New("the notes folder is not there, maybe since its disk is not connected")

// Past is what a note was from At on, until the next one.
type Past struct {
	// ID names the content, or is "" when there was no note.
	ID string
	// Path is what the note was called then.
	Path string
	At   time.Time
}

// Deleted is a note that is gone, and the last content that qbs has of it.
type Deleted struct {
	ID, Path string
	At       time.Time
}

// Large is a file that qbs keeps no version of as it is now.
type Large struct {
	Path string
	Size int64
}

// Change is a piece of the difference between two texts.
type Change struct {
	Kind ChangeKind
	Text string
}

// ChangeKind says what happened to the piece.
type ChangeKind string

const (
	Same    ChangeKind = "same"
	Added   ChangeKind = "added"
	Removed ChangeKind = "removed"
	// Skipped stands for text that is the same, and left out.
	Skipped ChangeKind = "skipped"
)

// History holds what the notes of one project were, or those of no project. It takes in every
// file in a project's note folders, and every one that IsLoose for no project, whoever
// changes it, except those that Keepable and Keeps leave out.
type History interface {
	// KeepAll takes in what changed in any note since it last looked, and returns the
	// files that are too big.
	KeepAll() ([]Large, error)
	// Keep takes in the note at path as it is now, and returns its ID, or "" when there is
	// none. It fails with ErrTooBig.
	Keep(path string) (id string, err error)
	// Tidy packs what is kept, so that it takes little room.
	Tidy() error
	// Of returns what the note at path was, the latest first, under earlier names too.
	Of(path string) ([]Past, error)
	// Deleted returns the notes that are gone, the latest first.
	Deleted() ([]Deleted, error)
	// Read returns the content called id, or an error matching fs.ErrNotExist.
	Read(id string) ([]byte, error)
	// Compare returns what makes the text called to of the one called from.
	Compare(from, to string) ([]Change, error)
}

// Finder says where the notes of the project in a folder are, as FindNotesUseCase does.
type Finder interface {
	Execute(project string) (shared.Notes, error)
}

// Histories holds the History of each project that qbs shows, and that of no project.
type Histories interface {
	// All returns that of every project with notes, or with only versions of them left, and
	// that of no project.
	All() ([]History, error)
	// Kept names the projects that have versions, whether or not they still have notes.
	Kept() ([]string, error)
}

// PastID returns the ID of content. It is the name that Git has for it.
func PastID(content []byte) string {
	sum := sha1.New()
	fmt.Fprintf(sum, "blob %d\x00", len(content))
	sum.Write(content)
	return hex.EncodeToString(sum.Sum(nil))
}

var pastID = regexp.MustCompile(`^[0-9a-f]{40}$`)

// IsPastID reports whether id can be the ID of a content.
func IsPastID(id string) bool { return pastID.MatchString(id) }

const (
	maxOther = 1 << 20   // of a file that is no text, such as a picture
	room     = 512 << 20 // that the versions of one project take before only small files get new ones
	maxSmall = 100 << 10
)

// Keeps reports whether a version is kept of a file with so many bytes, while the versions of
// its project take used. Pictures and 3D files hardly get smaller when they are packed, so a
// limit on each and one on all keep them from filling the disk.
func Keeps(size int64, text bool, used int64) bool {
	switch {
	case used >= room:
		return size <= maxSmall
	case text:
		return size <= shared.MaxFile
	}
	return size <= maxOther
}

// Keepable reports whether the file or folder called name, without what it is in, can have
// versions. Git takes no name that could be its own folder, on any system, and one would
// keep all others out. The rest is what no person wrote.
func Keepable(name string) bool {
	// Some file systems leave out letters that nobody sees.
	seen := strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name))
	return utf8.ValidString(name) && !strings.HasPrefix(seen, ".git") && !strings.HasPrefix(seen, "git~") &&
		!strings.HasPrefix(name, Unfinished) && !slices.Contains(shared.BuildOutput, name)
}

// Unfinished begins the name of a file that qbs still writes, which then takes a note's place.
const Unfinished = ".qbs-"
