package domain

import "strings"

const (
	StatusNotTheirs Refusal = "the status of an item is not a worker's to change; leave it as it is, or out for a new one"
	ItemNotTheirs   Refusal = "a worker changes only the item that it builds and those that it logged; to others it adds text at the end"
	EnoughLogged    Refusal = "one worker logs 50 items at most; name the rest in your report"
)

// mostLogged is how many items one worker may add.
const mostLogged = 50

// Worker is an AI that builds an item and writes to the backlog. What an item says of itself
// decides who works on it and what counts as finished, so one that was misled must not have that
// in hand.
type Worker struct {
	// theirs are the ids of the item that it builds and of those that it logged.
	theirs map[string]bool
	logged int
}

// NewWorker returns one that builds the item called builds, or none when that is "".
func NewWorker(builds string) *Worker { return &Worker{theirs: map[string]bool{builds: builds != ""}} }

// MayLog says why the worker may not add item, or "".
func (w *Worker) MayLog(item Item) Refusal {
	switch {
	case w.logged >= mostLogged:
		return EnoughLogged
	case strings.TrimSpace(item["status"]) != "open":
		return StatusNotTheirs
	}
	return ""
}

// Logged says that the item called id is the worker's from now on.
func (w *Worker) Logged(id string) { w.theirs[id], w.logged = true, w.logged+1 }

// MayMake says why the worker may not make to of item, or "".
func (w *Worker) MayMake(item, to Item) Refusal {
	if to["version"] != item["version"] {
		return Stale
	}
	if strings.TrimSpace(to["status"]) != strings.TrimSpace(item["status"]) {
		return StatusNotTheirs
	}
	if w.theirs[item["id"]] {
		return ""
	}
	for _, one := range []Item{item, to} {
		for field := range one {
			if field != "body" && item[field] != to[field] {
				return ItemNotTheirs
			}
		}
	}
	if !strings.HasPrefix(to["body"], item["body"]) {
		return ItemNotTheirs
	}
	return ""
}
