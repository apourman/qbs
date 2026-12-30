package domain

// Store keeps backlog items.
type Store interface {
	// List returns every item. When some cannot be read, it returns the rest with an
	// error naming them; without a list it returns none at all.
	List() ([]Item, error)
	// Get returns the item with id, or an error matching fs.ErrNotExist.
	Get(id string) (Item, error)
	// Put saves item under its id and returns it with its new version.
	Put(item Item) (Item, error)
	// Add saves item under the next free number and returns it with its id
	// and version. Concurrent adds never share a number.
	Add(item Item) (Item, error)
	// Read returns the item that text, a whole file, says. It has no version.
	Read(text string) Item
}

// AskLane says what keeps the item with id from being done, or "". The project's lane knows:
// only the user's own click on "I checked it" ends the wait for their check.
type AskLane interface {
	Execute(id string) (Refusal, error)
}
