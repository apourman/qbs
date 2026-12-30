package usecases

import (
	"errors"
	"io/fs"
	"maps"
	"strings"

	backlog "github.com/apourman/qbs/core/backlog/domain"
)

// SaveForWorkerInput is an item as a worker wants it.
type SaveForWorkerInput struct {
	// Item is all of it. A new one has no id, and any other the version that it was made from.
	Item backlog.Item
	// Theirs says that the worker builds it or logged it.
	Theirs bool
}

// SaveForWorkerUseCase logs or changes an item for a worker, which cannot write to the backlog
// itself. It never changes a status, so only the user can say that something is finished.
type SaveForWorkerUseCase struct{ store backlog.Store }

// NewSaveForWorkerUseCase returns the use case over store.
func NewSaveForWorkerUseCase(store backlog.Store) SaveForWorkerUseCase {
	return SaveForWorkerUseCase{store}
}

// Execute refuses what the rules for workers do, and changes made from a stale copy.
func (u SaveForWorkerUseCase) Execute(in SaveForWorkerInput) (UpdateItemResult, error) {
	if strings.TrimSpace(in.Item["title"]) == "" {
		return UpdateItemResult{Refusal: backlog.NoTitle}, nil
	}
	if in.Item["id"] == "" {
		return u.log(in.Item)
	}
	item, err := u.store.Get(in.Item["id"])
	if errors.Is(err, fs.ErrNotExist) {
		return UpdateItemResult{Refusal: backlog.Unknown}, nil
	}
	if err != nil {
		return UpdateItemResult{}, err
	}
	to := maps.Clone(in.Item)
	if strings.TrimSpace(to["status"]) == "" {
		to["status"] = item["status"]
	}
	if to["version"] != item["version"] {
		return UpdateItemResult{Refusal: backlog.Stale}, nil
	}
	if refusal := item.ByWorker(to, in.Theirs); refusal != "" {
		return UpdateItemResult{Refusal: refusal}, nil
	}
	if refusal := item.Put(to); refusal != "" {
		return UpdateItemResult{Refusal: refusal}, nil
	}
	item, err = u.store.Put(item)
	return UpdateItemResult{Item: item}, err
}

func (u SaveForWorkerUseCase) log(asked backlog.Item) (UpdateItemResult, error) {
	item := backlog.Item{}
	if refusal := item.Put(asked); refusal != "" {
		return UpdateItemResult{Refusal: refusal}, nil
	}
	item, refusal := backlog.New(item)
	if refusal == "" {
		refusal = backlog.Item{"status": "open"}.ByWorker(item, true)
	}
	if refusal != "" {
		return UpdateItemResult{Refusal: refusal}, nil
	}
	if item["source"] == "" {
		item["source"] = "a worker"
	}
	item, err := u.store.Add(item)
	return UpdateItemResult{Item: item}, err
}
