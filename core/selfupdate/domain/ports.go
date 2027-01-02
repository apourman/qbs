package domain

import shared "github.com/apourman/qbs/core/shared/domain"

// Releases reaches the published qbs releases, and knows which is the latest.
type Releases interface {
	shared.Releases
	// Latest returns the tag of the latest release, such as v1.2.3, and its text. It fails
	// with a shared.Unreachable or a shared.TurnedAway when GitHub does not say.
	Latest() (tag, notes string, err error)
}

// Checks keeps the last Check.
type Checks interface {
	// Kept returns it, or the zero Check when there was none.
	Kept() (Check, error)
	Keep(Check) error
}

// Executable is the installed qbs that is running.
type Executable interface {
	Platform() Platform
	// Installed is the version of the qbs in its place now, which may be another than the
	// one that runs.
	Installed() (string, error)
	// Replace puts the qbs in a release archive in its place, with the same
	// permissions, once that one has started, and has it start there again. When it fails,
	// with a shared.TakenForVirus where Windows is why, the installed one is unchanged.
	Replace(archive []byte) error
	// PutBack puts the qbs that Replace replaced in its place again, when the new one was taken
	// away since, and reports whether it did.
	PutBack() bool
	// ClearReplaced deletes what is left of earlier updates, but for a qbs that still runs.
	ClearReplaced()
	// Replaceable reports whether the user may replace it.
	Replaceable() bool
	// BySudo reports whether the user runs it as root with sudo.
	BySudo() bool
	// Finish starts the qbs that is installed now with FinishCommand, and returns
	// what it printed and its exit status. Report hears each thing that it is doing.
	Finish(report func(doing string)) (lines string, status int)
}
