package domain

import shared "github.com/apourman/qbs/core/shared/domain"

// NoOriginal says why nothing can be brought in from a place, in plain words.
type NoOriginal string

func (n NoOriginal) Error() string { return string(n) }

// Heads are the latest commits of a repository's branches, and Usual the branch that it shows.
type Heads struct {
	Commits map[string]string
	Usual   string
}

// Originals reads projects where they are, and changes nothing there. None of their hooks and
// settings runs.
type Originals interface {
	// Look says what is in place. It asks heads about the address of its code server. It fails
	// with NoOriginal where there is no project to bring in.
	Look(place shared.Place, heads func(address string) (Heads, error)) (Original, error)
}

// CodeServers are Forgejo, GitHub and any other server, as this computer reaches them.
type CodeServers interface {
	// Heads asks the repository at address for its branches.
	Heads(address string) (Heads, error)
	// Fetch brings all of its branches and tags into the repository in dir, as those of origin.
	// With tags, those that no branch reaches come too, for a dir that has none of its own.
	Fetch(dir, address string, tags bool) error
	// Connect has the repository in dir reach the one at address from then on, as origin, signed
	// in as New project would. It returns the name of the server for people, and fails when it
	// does not answer from dir.
	Connect(dir, address string) (server string, err error)
}

// CodeBrought is what came of bringing a project's code.
type CodeBrought struct {
	// Branch is the one that its files are of.
	Branch string
	// Updated are the branches that the lane has from the code server, since the folder was
	// behind, and Apart those of which both had commits that the other lacks: the lane has the
	// folder's, and the server's beside them as origin's.
	Updated, Apart []Branch
	// Server names the code server that the project is connected to, or is "" for none.
	Server string
	// Texts counts the links among the files that are only small text files here.
	Texts int
	// Small counts those of its files that are only pointers to large files here, which Git LFS gets.
	Small int
	// Problem says why the server did not answer, or "". The project is here all the same.
	Problem string
}

// Copies are the projects that are brought in on this computer. A copy has its place among the
// projects only once its code is whole.
type Copies interface {
	// Unfinished returns where the project called name is brought in from while that is not
	// done, or "".
	Unfinished(name string) string
	// CodeHere returns the code folder of name, and whether it is in its place.
	CodeHere(name string) (dir string, there bool)
	// Begin makes an empty repository for name, away from the projects, that remembers from.
	Begin(name, from string) (dir string, err error)
	// History copies all commits, branches and tags of the project in place to the repository
	// in dir, with its settings that come along and what Git leaves out there. It returns the
	// address of its code server, with who signs in, and the branch that the folder is on, or "".
	History(place shared.Place, dir string) (address, branch string, err error)
	// Compare compares the branches in dir with those of origin there.
	Compare(dir string) ([]Branch, error)
	// Take has branch be where origin has it, also one that is not there yet.
	Take(dir, branch string) error
	// CheckOut puts the files of branch in dir. It counts the links among them that are only small
	// text files here, since Windows lets only some users make links. Git keeps them as links. It
	// counts the pointers to large files too, which the user's own Git LFS replaces, where there is one
	// and the code server has them.
	CheckOut(dir, branch string) (texts, small int, err error)
	// Settle puts the code of name in its place, and remembers what came of bringing it.
	Settle(name string, brought CodeBrought) error
	// Brought returns what Settle remembered, until Finish.
	Brought(name string) CodeBrought
	// Files copies what Git leaves out of the project in place, at paths, to dir. Report hears
	// how many files are there. It returns links that were not made.
	Files(place shared.Place, dir string, paths []string, report func(done int)) (files int, left []string, err error)
	// Finish forgets that name was being brought in.
	Finish(name string) error
}
