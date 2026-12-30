package usecases

import (
	"errors"
	"io/fs"
	"strings"

	backlog "github.com/apourman/qbs/core/backlog/domain"
)

// SaveWorkersItemInput is an item as a worker wants it.
type SaveWorkersItemInput struct {
	Worker *backlog.Worker
	// Item is all of it. A new one has no id, and any other the version that it was made from.
	Item backlog.Item
}

// SaveWorkersItemUseCase logs or changes an item for a worker, which cannot write to the backlog
// itself. It never changes a status, so only the user can say that something is finished.
type SaveWorkersItemUseCase struct{ store backlog.Store }

// NewSaveWorkersItemUseCase returns the use case over store.
func NewSaveWorkersItemUseCase(store backlog.Store) SaveWorkersItemUseCase {
	return SaveWorkersItemUseCase{store}
}

// Execute refuses what a worker may not do, and changes made from a stale copy.
func (u SaveWorkersItemUseCase) Execute(in SaveWorkersItemInput) (UpdateItemResult, error) {
	to, refusal := in.Item.Named()
	if refusal == "" && strings.TrimSpace(to["title"]) == "" {
		refusal = backlog.NoTitle
	}
	if refusal != "" {
		return UpdateItemResult{Refusal: refusal}, nil
	}
	if to["id"] == "" {
		return u.log(in.Worker, to)
	}
	item, err := u.store.Get(to["id"])
	if errors.Is(err, fs.ErrNotExist) {
		return UpdateItemResult{Refusal: backlog.Unknown}, nil
	}
	if err != nil {
		return UpdateItemResult{}, err
	}
	if strings.TrimSpace(to["status"]) == "" {
		to["status"] = item["status"]
	}
	if refusal = in.Worker.MayMake(item, to); refusal == "" {
		refusal = item.Put(to)
	}
	if refusal != "" {
		return UpdateItemResult{Refusal: refusal}, nil
	}
	item, err = u.store.Put(item)
	return UpdateItemResult{Item: item}, err
}

func (u SaveWorkersItemUseCase) log(worker *backlog.Worker, asked backlog.Item) (UpdateItemResult, error) {
	item := backlog.Item{}
	refusal := item.Put(asked)
	if refusal == "" {
		item, refusal = backlog.New(item)
	}
	if refusal == "" {
		refusal = worker.MayLog(item)
	}
	if refusal != "" {
		return UpdateItemResult{Refusal: refusal}, nil
	}
	if item["source"] == "" {
		item["source"] = "a worker"
	}
	item, err := u.store.Add(item)
	if err == nil {
		worker.Logged(item["id"])
	}
	return UpdateItemResult{Item: item}, err
}
