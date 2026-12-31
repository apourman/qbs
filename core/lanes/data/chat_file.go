package data

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

type chatFile struct {
	Session   string      `json:"session"`
	Entries   []entryFile `json:"entries"`
	Question  int         `json:"question"`
	Unheard   []string    `json:"unheard"`
	Handed    []string    `json:"handed"`
	Answering bool        `json:"answering"`
	Trouble   troubleFile `json:"trouble"`
	Chosen    choiceFile  `json:"chosen"`
	Running   runningFile `json:"running"`
	List      listFile    `json:"list"`
}

type listFile struct {
	Items   []listedFile `json:"items"`
	Stopped bool         `json:"stopped"`
}

type listedFile struct {
	Item    string   `json:"item"`
	Title   string   `json:"title"`
	Touches []string `json:"touches"`
	Out     bool     `json:"out"`
	Left    string   `json:"left"`
}

type choiceFile struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type entryFile struct {
	N      int             `json:"n"`
	At     time.Time       `json:"at"`
	Kind   lanes.EntryKind `json:"kind"`
	Text   string          `json:"text"`
	List   []string        `json:"list"`
	Worker string          `json:"worker"`
}

// Chat implements lanes.Lanes.
func (f *Folder) Chat(project lanes.Project) (lanes.Chat, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.chat(project)
}

func (f *Folder) chat(project lanes.Project) (lanes.Chat, error) {
	var file chatFile
	err := read(filepath.Join(f.of(project), "chat.json"), &file)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return lanes.Chat{
		Session: file.Session, Entries: to(file.Entries, func(e entryFile) lanes.Entry { return lanes.Entry(e) }),
		Question: file.Question, Unheard: file.Unheard, Handed: file.Handed, Answering: file.Answering, Trouble: lanes.Trouble(file.Trouble),
		Chosen: lanes.Choice(file.Chosen), Running: runningIn(file.Running),
		List: lanes.List{Items: to(file.List.Items, func(l listedFile) lanes.Listed { return lanes.Listed(l) }), Stopped: file.List.Stopped},
	}, err
}

// UpdateChat implements lanes.Lanes.
//
// ponytail: it writes the whole conversation each time, a few hundred KB for a long one. A file
// that only grows would do less, once somebody notices.
func (f *Folder) UpdateChat(project lanes.Project, change func(*lanes.Chat)) (lanes.Chat, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	chat, err := f.chat(project)
	if err != nil {
		return chat, err
	}
	if len(chat.Entries) == 0 {
		if err := f.listed(project); err != nil {
			return chat, err
		}
	}
	change(&chat)
	return chat, write(filepath.Join(f.of(project), "chat.json"), chatFile{
		chat.Session, to(chat.Entries, func(e lanes.Entry) entryFile { return entryFile(e) }), chat.Question, chat.Unheard, chat.Handed, chat.Answering, troubleFile(chat.Trouble), choiceFile(chat.Chosen), runningOut(chat.Running),
		listFile{to(chat.List.Items, func(l lanes.Listed) listedFile { return listedFile(l) }), chat.List.Stopped},
	})
}
