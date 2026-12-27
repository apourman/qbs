package domain

import "fmt"

// Card is what a project's home says about it.
type Card struct {
	Slug, Name string
	SaveOnline bool
}

// Disk makes a project's folders on this computer.
type Disk interface {
	// Places returns the folder of projects and the notes vault, which is ""
	// when there is none.
	Places() (folder, vault string)
	// Find returns what is already there under slug.
	Find(slug string) (Found, error)
	// MakeHome makes the project's note folders in the vault, with its card, and
	// returns where. Without a vault it makes nothing and returns "".
	MakeHome(card Card) (dir string, err error)
	// MakeCode makes the code folder: a Git repository whose first commit is a
	// README, with links to the note folders. It returns where, and leaves one
	// that exists as it is.
	MakeCode(slug, name, about string) (dir string, err error)
}

// Checkout is the Git repository in a code folder.
type Checkout interface {
	// Head returns its latest commit.
	Head(dir string) (string, error)
	// Remote returns the address of the remote called name, or "".
	Remote(dir, name string) (string, error)
	AddRemote(dir, name, address string) error
	// DeclineCopy records whether the user wants no copy on GitHub, so that
	// ship-staged does not offer one.
	DeclineCopy(dir string, declined bool) error
}

// Repository is a project's repository on a host.
type Repository struct {
	// Name is its owner and name, such as me/recipe-box.
	Name           string
	Private, Empty bool
	// Address is what Git reaches it by.
	Address string
}

// Refusal says why the project may not use r, which was there before, or "".
// Mine says that what is in it came from an earlier run for the project.
func (r Repository) Refusal(host string, mine bool) string {
	switch {
	case !r.Private:
		return fmt.Sprintf("%s already has a repository called %s, and everyone can see it. Nothing was changed there.", host, r.Name)
	case !r.Empty && !mine:
		return fmt.Sprintf("%s already has a repository called %s with something in it. Nothing was changed there.", host, r.Name)
	}
	return ""
}

// Copy is a repository on GitHub that Forgejo keeps up to date.
type Copy struct {
	// Key is the public key Forgejo signs in to it with.
	Key string
	// Problem is what went wrong the last time, or "".
	Problem string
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
}

// Forgejo is the user's own Git server.
type Forgejo interface {
	Host
	// Push sends the main branch in dir to repository, as main and as next.
	// Origin must be its address.
	Push(dir string, repository Repository) error
	// Copy returns the copy of repository kept at address, making it when there
	// is none.
	Copy(repository Repository, address string) (Copy, error)
	// Uncopy stops the copies of repository that Copy made.
	Uncopy(repository Repository) error
	// Update brings repository's copies up to date. When it fails, their Problem
	// says why.
	Update(repository Repository) error
}

// GitHub is where the copies are.
type GitHub interface {
	Host
	// Allow lets the holder of key write to repository, and to nothing else.
	Allow(repository Repository, key string) error
	// Head returns the latest commit of branch, or "" when it has none.
	Head(repository Repository, branch string) (string, error)
}
