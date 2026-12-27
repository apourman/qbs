package domain

// Item is one backlog item of a project.
type Item struct {
	Project, ID, Title, Kind, Area, Status, Created string
	// WaitsOn lists the item numbers that must be done first.
	WaitsOn string
	// Text is the item's Markdown.
	Text string
}

// Finished reports whether nothing is left to do on the item.
func (i Item) Finished() bool { return i.Status == "done" || i.Status == "dropped" }

// NeedsYou reports whether the item's status is none of those the work moves
// through by itself, such as triage: a person has to decide what happens to it.
func (i Item) NeedsYou() bool { return i.Status != "open" && i.Status != "doing" && !i.Finished() }
