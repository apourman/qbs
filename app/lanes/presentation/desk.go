package presentation

import (
	"encoding/json"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// SaveForWorker logs or changes an item for a worker.
type SaveForWorker interface {
	Execute(in items.SaveForWorkerInput) (items.UpdateItemResult, error)
}

// Desk is the way in for a worker to its project's backlog, which it can only read. It implements
// lanes.BacklogDesk. Anything in a sandbox can ask here, so an answer trusts nothing that it is told.
type Desk struct {
	ListItems     ListItems
	SaveForWorker SaveForWorker
}

const (
	// mostLogged is how many items one worker may add, and longestAsked how long a question may be.
	mostLogged   = 50
	longestAsked = 1 << 20
	// failed names no reason, since that could have a path of the user's in it.
	failed = "qbs could not read or write the backlog on the user's computer"
)

type deskAnswer struct {
	Item    backlog.Item `json:"item,omitempty"`
	Refused string       `json:"refused,omitempty"`
	Missing bool         `json:"missing,omitempty"`
}

// For implements lanes.BacklogDesk. The items that the worker logs are its own until it ends.
func (d Desk) For(_ lanes.Project, worker lanes.Worker) func([]byte) []byte {
	theirs, logged := map[string]bool{worker.Item: worker.Item != ""}, 0
	return func(asked []byte) []byte {
		var in struct {
			Do   string
			Item backlog.Item
		}
		answer := deskAnswer{}
		switch err := json.Unmarshal(asked, &in); {
		case len(asked) > longestAsked:
			answer.Refused = "this is too long for the backlog; put it in the research and name that in the item"
		case err != nil || in.Do != "get" && in.Do != "save":
			answer.Refused = "qbs does not know this"
		case in.Do == "get":
			answer = d.get(in.Item["id"])
		case in.Item["id"] == "" && logged == mostLogged:
			answer.Refused = "one worker logs 50 items at most; name the rest in your report"
		default:
			saved, err := d.SaveForWorker.Execute(items.SaveForWorkerInput{Item: in.Item, Theirs: theirs[in.Item["id"]]})
			switch {
			case err != nil:
				answer.Refused = failed
			case saved.Refusal != "":
				answer.Refused = string(saved.Refusal)
			default:
				answer.Item = saved.Item
				if in.Item["id"] == "" {
					theirs[saved.Item["id"]], logged = true, logged+1
				}
			}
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
