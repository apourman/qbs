package domain

import (
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// SavingPlace is where the notes are saved besides this computer's notes folder.
type SavingPlace string

const (
	InForgejo SavingPlace = "forgejo"
	OnGitHub  SavingPlace = "github"
)

// SavingPlaces are all of them.
var SavingPlaces = []SavingPlace{InForgejo, OnGitHub}

// SavedNotes is what the repository for the notes is called until the user names another.
const SavedNotes = "qbs-notes"

const (
	NoSuchPlace  Refusal = "There is no such place to save notes in."
	NotConnected Refusal = "It is not connected. Connect it first, above."
	NoRepository Refusal = "This name does not work. Use letters, numbers, dots and dashes, such as qbs-notes."
	NotSavedYet  Refusal = "Your notes are not saved there. Turn it on first."
	OtherNow     Refusal = "This file changed just now. Look at it again first."
	OtherAccount Refusal = "Another account is signed in there than the one your notes are saved with. Sign in with that one, or turn saving off and on again to use this one."
	NoSuchCopy   Refusal = "This project is not there any more."
)

// ErrNoGitHub says that the user disconnected it, while the notes are to be saved there.
var ErrNoGitHub = errors.New("GitHub is not connected.")

var repositoryName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// RepositoryRefusal says why the repository for the notes cannot be called name, or "".
func RepositoryRefusal(name string) Refusal {
	if !repositoryName.MatchString(name) || strings.HasSuffix(name, ".git") || strings.HasSuffix(name, ".") {
		return NoRepository
	}
	return ""
}

// Target is what the user chose for a SavingPlace, and how saving there goes.
type Target struct {
	// Server is where Repository is. Without a Repository nothing was chosen yet.
	Server, Repository string
	// Off says that the user turned it off.
	Off bool
	// Saved is when something last arrived.
	Saved time.Time
	// Problem says what is wrong since Since, or is "".
	Problem string
	Why     shared.WhyNotSent
	Since   time.Time
}

// Fails returns t once saving there stopped at now for why.
func (t Target) Fails(problem string, why shared.WhyNotSent, now time.Time) Target {
	if t.Problem == "" {
		t.Since = now
	}
	t.Problem, t.Why = problem, why
	return t
}

// Works returns t without a problem.
func (t Target) Works() Target {
	t.Problem, t.Why, t.Since = "", "", time.Time{}
	return t
}

// patience is how long a server may give no answer before the user hears of it on Home.
// Notes are to be saved within ten minutes.
const patience = 10 * time.Minute

// NeedsAttention reports whether the user should know at now that saving does not work.
func (t Target) NeedsAttention(now time.Time) bool {
	return t.Problem != "" && (t.Why != shared.NoAnswer || now.Sub(t.Since) >= patience)
}

// CanBeginAgain reports whether BeginSavingAgainUseCase helps.
func (t Target) CanBeginAgain() bool {
	return t.Why == shared.RepositoryGone || t.Why == shared.BranchGone || t.Why == shared.BranchChanged
}

// Targets keeps the Target of each SavingPlace.
type Targets interface {
	Targets() (map[SavingPlace]Target, error)
	// Change makes of the target of place what change returns.
	Change(place SavingPlace, change func(Target) Target) error
}

// Server is a Forgejo, or GitHub.
type Server interface {
	// Where returns its address, or "" while none is connected, and whether it is on this
	// computer. It asks the server nothing. Its error says why it cannot be used.
	Where() (server string, here bool, err error)
	// Make makes the private repository called name, unless it is there, and returns its
	// whole name. It fails when others can see that one.
	Make(name string) (repository string, made bool, err error)
	// Send asks the server whether only the user can see the repository, and only then sends
	// the parcel. It overwrites and deletes nothing there. It fails with a shared.NotSent.
	Send(repository string, parcel shared.Parcel) error
}

// Choice says whether a project's notes may leave this computer.
type Choice string

const (
	// NotAsked says that the user has not chosen, so they do not.
	NotAsked Choice = ""
	Online   Choice = "yes"
	OnlyHere Choice = "no"
)

// ChoiceOf is Online or OnlyHere.
func ChoiceOf(online bool) Choice {
	if online {
		return Online
	}
	return OnlyHere
}

// LeftOut is a file that is not saved anywhere else, though versions of it are kept here.
type LeftOut struct {
	// ID names what it holds now.
	Path, ID string
	// Found says why, unless the user chose it.
	Found []Finding
	// Chosen says that the user wants it to stay here.
	Chosen bool
}

// Sent is what one SavingPlace has of a project's notes.
type Sent struct {
	Server, Repository, Branch string
	// Commit is the last one that arrived there, at At.
	Commit string
	At     time.Time
	// Stuck is shared.BranchGone or shared.BranchChanged when somebody did that to the branch.
	// BeginSavingAgainUseCase goes by it.
	Stuck shared.WhyNotSent `json:",omitempty"`
}

// Next returns the branch to go on with when somebody changed the one there was.
func (s Sent) Next() string {
	start, n := s.Branch, 2
	if i := strings.LastIndex(s.Branch, "--"); i > 0 {
		if was, err := strconv.Atoi(s.Branch[i+2:]); err == nil {
			start, n = s.Branch[:i], was+1
		}
	}
	return start + "--" + strconv.Itoa(n)
}

// Copy is what may be saved elsewhere of one project's notes, or of those of no project.
type Copy interface {
	// Project is its name, or "" for the notes of no project.
	Project() string
	// Folder is where its notes are.
	Folder() string
	Choice() (Choice, error)
	Choose(Choice) error
	// Build takes in what changed in the notes and brings the copy up to date. It returns its
	// latest commit, or "" when there is nothing to save. Nothing that seems to be a key or a
	// password is in any of its commits.
	Build() (commit string, err error)
	// Dir is the repository that has it.
	Dir() string
	// LeftOut returns the files that the last Build left out, and ready whether there was one.
	LeftOut() (list []LeftOut, ready bool)
	// Large returns the files that are too big to keep versions of.
	Large() []Large
	// Settle has the file at path go into the copy, though it seems to hold a key, or stay out
	// of it. It fails with ErrChanged when the file no longer has the content called id.
	Settle(path, id string, save bool) error
	Sent(SavingPlace) (Sent, error)
	Remember(SavingPlace, Sent) error
}

// Copies are those of all projects that qbs shows, and that of no project.
type Copies interface {
	Copies() ([]Copy, error)
}

var noBranch = regexp.MustCompile(`[\x00-\x20\x7f~^:?*\[\]\\@{}/-]+|\.\.+[\x00-\x20~^:?*.-]*`)

// Branch returns the branch for the notes whose versions are in the repository at dir.
func Branch(dir string) string {
	name := noBranch.ReplaceAllString(strings.TrimSuffix(filepath.Base(dir), ".git"), "-")
	return strings.TrimLeft(name, ".-")
}
