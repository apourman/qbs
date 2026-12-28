// Package domain holds what coding agents used, as their logs tell it.
package domain

import "time"

// Agent is the coding agent that used the tokens.
type Agent string

const (
	Claude Agent = "Claude"
	Codex  Agent = "Codex"
)

// Tokens counts tokens by kind. Input leaves out what was read from or written
// to a cache.
type Tokens struct{ Input, Output, CacheRead, CacheWrite int64 }

// Total is every token, whatever its kind.
func (t Tokens) Total() int64 { return t.Input + t.Output + t.CacheRead + t.CacheWrite }

// Plus adds two counts.
func (t Tokens) Plus(more Tokens) Tokens {
	return Tokens{t.Input + more.Input, t.Output + more.Output, t.CacheRead + more.CacheRead, t.CacheWrite + more.CacheWrite}
}

// Since is how much a running total rose since it was before. A total that fell
// started over, so it rose by nothing.
func (t Tokens) Since(before Tokens) Tokens {
	return Tokens{
		max(t.Input-before.Input, 0), max(t.Output-before.Output, 0),
		max(t.CacheRead-before.CacheRead, 0), max(t.CacheWrite-before.CacheWrite, 0),
	}
}

// Entry is one use of tokens that a log tells of.
type Entry struct {
	// ID names the reply. A log can tell of one reply several times. It is
	// empty where each entry is a use of its own.
	ID     string
	Agent  Agent
	Model  string
	Folder string
	Tokens Tokens
}

// synthetic is the model Claude Code names in replies it wrote itself.
const synthetic = "<synthetic>"

// Counts reports whether a model used the entry's tokens.
func (e Entry) Counts() bool { return e.Model != synthetic && e.Tokens.Total() > 0 }

// Logs reads what coding agents wrote down on this computer.
type Logs interface {
	// Entries returns what was used since then, in the same order each time.
	Entries(since time.Time) ([]Entry, error)
	// Project returns the folder of the project that folder belongs to.
	Project(folder string) string
}
