package presentation

import (
	"encoding/json"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// SaveWorkersItem logs or changes an item for a worker.
type SaveWorkersItem interface {
	Execute(in items.SaveWorkersItemInput) (items.UpdateItemResult, error)
}

// Desk is the way in for a worker to its project's backlog, which it can only read. It implements
// lanes.BacklogDesk, as contracts/worker-desk.md says. Anything in a sandbox can ask here.
type Desk struct {
	ListItems       ListItems
	SaveWorkersItem SaveWorkersItem
}

const (
	longestAsked = 1 << 20
	// failed names no reason, since that could have a path of the user's in it.
	failed = "qbs could not read or write the backlog on the user's computer"
)

type deskAnswer struct {
	Item    map[string]string `json:"item,omitempty"`
	Refused string            `json:"refused,omitempty"`
	Missing bool              `json:"missing,omitempty"`
}

// For implements lanes.BacklogDesk. The items that the worker logs are its own until it ends.
func (d Desk) For(_ lanes.Project, worker lanes.Worker) func([]byte) []byte {
	writes := backlog.NewWorker(worker.Item)
	return func(asked []byte) []byte {
		var in struct {
			Do   string
			Item map[string]string
		}
		answer := deskAnswer{}
		switch err := json.Unmarshal(asked, &in); {
		case len(asked) > longestAsked:
			answer.Refused = "this is too long for the backlog; put it in the research and name that in the item"
		case err == nil && in.Do == "get":
			answer = d.get(in.Item["id"])
		case err == nil && in.Do == "save":
			saved, err := d.SaveWorkersItem.Execute(items.SaveWorkersItemInput{Worker: writes, Item: in.Item})
			if answer.Item, answer.Refused = saved.Item, string(saved.Refusal); err != nil {
				answer = deskAnswer{Refused: failed}
			}
		default:
			answer.Refused = "qbs does not know this"
		}
		said, _ := json.Marshal(answer) // strings always can
		return said
	}
}

func (d Desk) get(id string) deskAnswer {
	list, err := d.ListItems.Execute()
	for _, item := range list {
		if item["id"] == id {
			delete(item, "waits-on")
			return deskAnswer{Item: item}
		}
	}
	if err != nil {
		return deskAnswer{Refused: failed}
	}
	return deskAnswer{Missing: true}
}
