package domain

import "time"

// Parcel is a commit of a Git repository on this computer, to be sent to a server.
type Parcel struct {
	// Dir is the folder of the repository, which has no files checked out.
	Dir, Commit string
	// Server is the one that the user chose, so it goes to no other.
	Server string
	// Branch is where it goes, and Last the commit that qbs sent there before it, or "".
	Branch, Last string
}

// Fetched is the ref that a SavedBranch comes to in a repository on this computer, until its commits
// are used there.
const Fetched = "refs/qbs/back"

// SavedBranch is what a server has of a Parcel that was sent there, maybe by another computer.
type SavedBranch struct {
	Name, Commit string
	At           time.Time
}

// WhyNotSent is what stands in the way of a Parcel.
type WhyNotSent string

const (
	// NoAnswer says that the server cannot be reached now.
	NoAnswer WhyNotSent = "no answer"
	// NotPrivate says that others can see the repository, or that it passes on what it gets.
	NotPrivate WhyNotSent = "not private"
	// RepositoryGone says that there is no such repository any more.
	RepositoryGone WhyNotSent = "repository gone"
	// BranchGone says that somebody deleted what qbs had sent.
	BranchGone WhyNotSent = "branch gone"
	// BranchChanged says that somebody else changed it.
	BranchChanged WhyNotSent = "branch changed"
	// OtherReason is the rest, such as a sign-in that has ended.
	OtherReason WhyNotSent = "other"
)

// OfBranch reports whether it is about one branch, so that others can go.
func (w WhyNotSent) OfBranch() bool { return w == BranchGone || w == BranchChanged }

// NotSent is the error of a Parcel that did not arrive.
type NotSent struct {
	Why WhyNotSent
	// Says is for people, and holds no password or key.
	Says string
}

func (n NotSent) Error() string { return n.Says }
