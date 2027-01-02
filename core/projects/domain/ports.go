package domain

import (
	"context"
	"fmt"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Card is what a project's home says about it.
type Card struct {
	Slug, Name string
	SaveOnline bool
	// SaveOnlineNotOffered says that the user was never asked about SaveOnline.
	SaveOnlineNotOffered bool
}

// Places are where new projects go on this computer.
type Places struct {
	// Folder holds the code folders, and Notes a folder of notes for each project.
	Folder, Notes string
	// NotesNew says that Notes is not there yet. The first project makes it.
	NotesNew bool
}

// Disk makes a project's folders on this computer.
type Disk interface {
	// Places returns them. Folder is there even when it fails.
	Places() (Places, error)
	// MakeNotes makes the folder path for notes, unless it is there, and sees to it
	// that notes can be written in it.
	MakeNotes(path string) error
	// Find returns what is already there under slug.
	Find(slug string) (Found, error)
	// MakeHome makes the project's folder of notes, with its card, and returns
	// where. The card says that the notes are there, unless the code folder has some.
	MakeHome(card Card) (dir string, err error)
	// MakeCode makes the code folder: a Git repository whose first commit is a
	// README. It returns where. One that exists only loses the empty folders and the
	// links for notes that the card made useless.
	MakeCode(slug, name, about string) (dir string, err error)
}

// Git is the program Git and what it knows about the user.
type Git interface {
	// Author returns the name and email Git writes on changes in a new repository in
	// folder. Each is "" when it has none. It fails when Git cannot be used, or folder
	// cannot be written in.
	Author(folder string) (Author, error)
	// FolderAuthor returns those of Author that a setting made for folder gives, which
	// writing the user's own settings may not change. The others are "".
	FolderAuthor(folder string) (Author, error)
	// SetAuthor writes those that are not "" to the user's own settings.
	SetAuthor(Author) error
}

// OwnGit is the Git that qbs can bring for a computer that has none.
type OwnGit interface {
	// State says which Git is in use.
	State() shared.GitState
	// Bring has qbs use its own, fetching it unless it is there. With a Git of the user's it
	// does nothing.
	Bring(ctx context.Context) error
}

// Checkout is the Git repository in a code folder.
type Checkout interface {
	// Head returns its latest commit.
	Head(dir string) (string, error)
	// Remote returns the address of the remote called name, or "".
	Remote(dir, name string) (string, error)
	AddRemote(dir, name, address string) error
	// MoveRemote has the remote called name lead to address, and remembers where it led.
	MoveRemote(dir, name, address string) error
	// CameFrom returns where a remote led before MoveRemote, without who signs in, or "".
	CameFrom(dir string) string
	// DeclineCopy records whether the user wants no copy on GitHub, so that
	// ship-staged does not offer one.
	DeclineCopy(dir string, declined bool) error
	// RemoveRemote forgets the remote called name.
	RemoveRemote(dir, name string) error
	// Branches returns the names of the branches in dir, and the one that is its main one:
	// origin's, or else main, master or the one checked out.
	Branches(dir string) (names []string, byDefault string, err error)
	// TakeBranches makes a branch of each that only origin has.
	TakeBranches(dir string) error
	// Unsent returns what branch has that no branch of origin has. mark is looked for in the
	// messages of those commits, unless it is "".
	Unsent(dir, branch, mark string) (Unsent, error)
	// Holds reports whether the history of branch has commit in it.
	Holds(dir, branch, commit string) (bool, error)
}

// Repository is a project's repository on a host.
type Repository struct {
	// Name is its owner and name, such as me/recipe-box.
	Name           string
	Private, Empty bool
	// Address is what Git reaches it by.
	Address string
	// WithQbs says that it is in the Forgejo that comes with qbs, which runs no workflows.
	WithQbs bool
}

// Refusal says why the project may not use r, which was there before, or "".
// Mine says that what is in it came from an earlier run for the project.
func (r Repository) Refusal(host string, mine bool) string {
	problem := ""
	switch {
	case !r.Private:
		problem = ", and everyone can see it"
	case !r.Empty && !mine:
		problem = " with something in it"
	default:
		return ""
	}
	return fmt.Sprintf("%s already has a repository called %s%s. Nothing was changed there. Choose another name, or change where this code should live.", host, r.Name, problem)
}

// Copy is a repository on GitHub that Forgejo keeps up to date.
type Copy struct {
	// Key is the public key Forgejo signs in to it with, or "" where it signs in otherwise.
	Key string
	// Problem is what went wrong the last time, or "".
	Problem string
	// To is its owner and name on GitHub, and ID what Forgejo calls the sending there.
	To, ID string
}

// TakesLarge reports whether Forgejo sends large files to c. It does not where it signs in with a key.
func (c Copy) TakesLarge() bool { return c.Key == "" }

// NotConnected is the error of a Host the user has not connected, and says what is
// missing. Any other means that a connection no longer works.
type NotConnected string

func (n NotConnected) Error() string { return string(n) }

// NeedsToken is the error of a Host that no longer takes the saved token. A new one
// helps.
type NeedsToken string

func (n NeedsToken) Error() string { return string(n) }

// NotInstalled is the error of a GitHub without its program. It holds the command that
// installs it, or "" when qbs knows none for this computer.
type NotInstalled string

func (n NotInstalled) Error() string {
	return "GitHub's own program, gh, is not installed on this computer."
}

// Host is somewhere to keep repositories. Errors say in plain words what is
// wrong, and never hold a password or token.
type Host interface {
	// Account returns who the user is there.
	Account() (string, error)
	// Repository returns the user's repository called slug, or an error matching
	// fs.ErrNotExist.
	Repository(slug string) (Repository, error)
	// Create makes a private, empty one.
	Create(slug, about string) (Repository, error)
	// Head returns the latest commit of branch, or "" when it has none.
	Head(repository Repository, branch string) (string, error)
	// Push sends the main branch in dir to repository, as main and as next, for dir to
	// know as origin. It overwrites nothing there.
	Push(dir string, repository Repository) error
}

// Shelf is a Host as another computer finds it.
type Shelf interface {
	Account() (string, error)
	// Repositories returns those that the user owns there, but for copies of other people's.
	Repositories() ([]Repository, error)
}

// Tags says which tags go along with branches.
type Tags string

const (
	NoTags Tags = ""
	// ReachedTags are those with a message, on commits that go.
	ReachedTags Tags = "reached"
	AllTags     Tags = "all"
)

// Server is a Forgejo that answers at Address.
type Server struct{ Address, Version string }

// SignIn keeps how qbs signs in to the user's Forgejo.
type SignIn interface {
	// Try asks the Forgejo at login's address who the user is. Its error says in plain
	// words what is wrong, and never holds the token.
	Try(login Login) error
	// Save keeps login where only the user can read its token.
	Save(login Login) error
	// Forget deletes the token.
	Forget() error
}

// Forgejo is the user's own Git server.
type Forgejo interface {
	Host
	// Address returns its web address, or "" when there is none qbs can use.
	Address() string
	// Nearby returns a Forgejo found on this computer, or nothing.
	Nearby() Server
	// Copy returns the copy of repository kept at address, making it when there
	// is none.
	Copy(repository Repository, address string) (Copy, error)
	// Uncopy stops the copies of repository that Copy made.
	Uncopy(repository Repository) error
	// Update brings repository's copies up to date. When it fails, their Problem
	// says why.
	Update(repository Repository) error
	// Named returns the repository of this Forgejo that the remote at address leads to.
	Named(address string) (Repository, bool)
	// Branches returns each branch of repository with its latest commit.
	Branches(repository Repository) (map[string]string, error)
	// Has reports whether repository has commit.
	Has(repository Repository, commit string) (bool, error)
	// Send pushes branches of dir to repository as they are, with tags, overwriting nothing
	// there, for dir to know it as origin. Git in dir may sign in by itself from then on.
	// Before them go the large files that repository lacks, of those that branches and what was
	// sent before point at. Going hears how far those are, and ends all of it with an error by
	// returning false. What is left of them holds up nothing else.
	Send(dir string, repository Repository, branches []string, tags Tags, going func(Sending) bool) (LargeLeft, error)
	// Left returns the large files that repository lacks, of those that what dir sent to it
	// points at.
	Left(dir string, repository Repository) (LargeLeft, error)
	// Tags returns each tag of repository with its commit.
	Tags(repository Repository) (map[string]string, error)
	// Copies returns every copy of repository on GitHub, and StopCopy ends one.
	Copies(repository Repository) ([]Copy, error)
	StopCopy(repository Repository, copied Copy) error
}

// GitHubSignIn is how the user signs in to GitHub on this computer.
type GitHubSignIn interface {
	// SignedIn returns who is signed in, whether or not qbs may use it.
	SignedIn() (string, error)
	// SignIn calls show with a code and waits until the user has typed it on GitHub. It
	// gives up when ctx ends.
	SignIn(ctx context.Context, show func(code string)) error
}

// GitHub holds a project's code, or a copy of it.
type GitHub interface {
	Host
	// Allow lets the holder of key write to repository, and to nothing else.
	Allow(repository Repository, key string) error
	// Branches returns each branch of repository with its latest commit.
	Branches(repository Repository) (map[string]string, error)
	// Tags returns each tag of repository with its commit.
	Tags(repository Repository) (map[string]string, error)
	// Look returns the repository called by its owner and name, or an error matching
	// fs.ErrNotExist.
	Look(name string) (Repository, error)
}
