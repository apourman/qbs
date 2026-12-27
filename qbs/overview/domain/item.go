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
