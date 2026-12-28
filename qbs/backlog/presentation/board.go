package presentation

import (
	"io/fs"

	backlog "github.com/apourman/qbs/qbs/backlog/domain"
	app "github.com/apourman/qbs/qbs/backlog/usecases"
)

// The use cases behind the board's page.
type (
	// ListItems is the use case behind the board.
	ListItems interface {
		Execute() ([]backlog.Item, error)
	}
	// CreateItem is the use case behind New item and qbs backlog new.
	CreateItem interface {
		Execute(item backlog.Item) (app.CreateItemResult, error)
	}
	// UpdateItem is the use case behind every change to an item.
	UpdateItem interface {
		Execute(in app.UpdateItemInput) (app.UpdateItemResult, error)
	}
	// ListSpecs is the use case behind the links from items to specs.
	ListSpecs interface{ Execute() []string }
	// GetSpec is the use case behind specs/<area>/spec.md.
	GetSpec interface {
		Execute(area string) (fs.File, error)
	}
	// GetAsset is the use case behind assets/<name>.
	GetAsset interface {
		Execute(name string) (fs.File, error)
	}
)

// Board serves one project's backlog with the use cases the composition root wires in.
type Board struct {
	ListItems  ListItems
	CreateItem CreateItem
	UpdateItem UpdateItem
	ListSpecs  ListSpecs
	GetSpec    GetSpec
	GetAsset   GetAsset
}

// itemView is an item as the page reads and sends it: its frontmatter keys, custom ones
// included, beside "id", "body", "version" and "waits-on".
type itemView map[string]string

// listView is the whole backlog as the page reads it.
type listView struct {
	Items []itemView `json:"items"`
	// Problem names the items that could not be read, or is "".
	Problem string `json:"problem"`
}

// opens lets net/http serve what a use case opens.
type opens func(name string) (fs.File, error)

// Open implements fs.FS.
func (o opens) Open(name string) (fs.File, error) { return o(name) }
