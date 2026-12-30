package data

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	backlog "github.com/apourman/qbs/core/backlog/domain"
)

// Desk is the backlog in a worker's sandbox, where its files can only be read. What is to be
// written it asks of the qbs on the computer, which decides: a question is a file in Asking, and
// so is the answer (contracts/worker-desk.md).
type Desk struct {
	Store
	Asking string
}

type (
	deskQuestion struct {
		Do   string            `json:"do"`
		Item map[string]string `json:"item"`
	}
	deskAnswer struct {
		Item    map[string]string `json:"item"`
		Refused string            `json:"refused"`
		// Missing says that there is no such item.
		Missing bool `json:"missing"`
	}
)

// Get returns the item as it is on the computer, since a shared file lags by some seconds.
func (d Desk) Get(id string) (backlog.Item, error) { return d.ask("get", backlog.Item{"id": id}) }

// Put asks for the item to be changed.
func (d Desk) Put(item backlog.Item) (backlog.Item, error) { return d.ask("save", item) }

// Add asks for a new one.
func (d Desk) Add(item backlog.Item) (backlog.Item, error) {
	delete(item, "id")
	return d.ask("save", item)
}

// patience is longer than any answer takes.
const patience = 30 * time.Second

func (d Desk) ask(do string, item backlog.Item) (backlog.Item, error) {
	asked, err := json.Marshal(deskQuestion{do, item})
	if err != nil {
		return nil, err
	}
	at := filepath.Join(d.Asking, rand.Text())
	if err := os.WriteFile(at+".part", asked, 0o600); err != nil {
		return nil, fmt.Errorf("ask the qbs on the computer: %w", err)
	}
	if err := os.Rename(at+".part", at+".ask"); err != nil {
		return nil, err
	}
	for began := time.Now(); time.Since(began) < patience; time.Sleep(50 * time.Millisecond) {
		said, err := os.ReadFile(at + ".answer")
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		_ = os.Remove(at + ".answer")
		var answer deskAnswer
		if err == nil {
			err = json.Unmarshal(said, &answer)
		}
		switch {
		case err != nil:
			return nil, err
		case answer.Missing:
			return nil, fmt.Errorf("item %q: %w", item["id"], fs.ErrNotExist)
		case answer.Refused != "":
			return nil, errors.New(answer.Refused)
		}
		return answer.Item, nil
	}
	_ = os.Remove(at + ".ask")
	return nil, errors.New("the qbs on the computer does not answer, so nothing was written")
}
