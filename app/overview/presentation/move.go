package presentation

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	moving "github.com/apourman/qbs/core/notes/usecases"
)

// The use cases that move a project's notes. Each takes the folder of its code.
type (
	// ShowMove says what moving them would do.
	ShowMove interface {
		Execute(project string) (moving.ShownMove, error)
	}
	// MoveNotes moves them to the notes folder.
	MoveNotes interface {
		Execute(project string) (moving.MovedNotes, error)
	}
	// MoveNotesBack has the project use its old folder again.
	MoveNotesBack interface {
		Execute(project string) (moving.MovedBack, error)
	}
	// LetOldNotesGo deletes the old folder.
	LetOldNotesGo interface {
		Execute(moving.LetOldNotesGoInput) (moving.LetGo, error)
	}
)

// NoteMover moves the notes of one project.
type NoteMover struct {
	ShowMove      ShowMove
	MoveNotes     MoveNotes
	MoveNotesBack MoveNotesBack
	LetOldNotesGo LetOldNotesGo
}

// moveView is where a project's notes are, with ~ for the home directory.
type moveView struct {
	State   notes.State       `json:"state"`
	Home    string            `json:"home"`
	Beside  []string          `json:"beside"`
	Links   map[string]string `json:"links"`
	Files   int               `json:"files"`
	Bytes   int64             `json:"bytes"`
	Here    int               `json:"here"`
	Tracked int               `json:"tracked"`
	Working bool              `json:"working"`
	Last    time.Time         `json:"last"`
	CutOff  bool              `json:"cutOff"`
	Changed []string          `json:"changed"`
	Missing []string          `json:"missing"`
	Refusal string            `json:"refusal"`
}

// doneView is what came of a change to that: Refusal, or what was counted.
type doneView struct {
	Refusal  string   `json:"refusal"`
	Compared int      `json:"compared,omitempty"`
	Here     int      `json:"here,omitempty"`
	Relinked int      `json:"relinked,omitempty"`
	Brought  int      `json:"brought,omitempty"`
	Deleted  int      `json:"deleted,omitempty"`
	Left     []string `json:"left,omitempty"`
}

// addMove adds what moves notes to mux.
func addMove(mux *http.ServeMux, page Page) {
	mux.HandleFunc("GET /api/notes-place/{project}", func(w http.ResponseWriter, r *http.Request) {
		code, mover, err := page.MoveNotes(r.PathValue("project"))
		if err != nil {
			fail(w, err)
			return
		}
		m, err := mover.ShowMove.Execute(code)
		if err != nil {
			fail(w, err)
			return
		}
		links := map[string]string{}
		for folder, at := range m.Links {
			links[short(folder)] = short(at)
		}
		web.Send(w, http.StatusOK, moveView{
			m.State, short(m.Home), views(m.Beside, short), links, m.Files, m.Bytes, m.Here, m.Tracked,
			m.Working, m.Last, m.CutOff, append([]string{}, m.Changed...), append([]string{}, m.Missing...), brief(m.Refusal),
		})
	})
	for does, execute := range map[string]func(mover NoteMover, code string, missing []string) (doneView, error){
		"move": func(mover NoteMover, code string, _ []string) (doneView, error) {
			m, err := mover.MoveNotes.Execute(code)
			return doneView{Refusal: m.Refusal, Compared: m.Compared, Here: m.Here, Relinked: m.Relinked}, err
		},
		"back": func(mover NoteMover, code string, _ []string) (doneView, error) {
			b, err := mover.MoveNotesBack.Execute(code)
			return doneView{Refusal: b.Refusal, Brought: b.Brought, Left: b.Left}, err
		},
		"delete-old": func(mover NoteMover, code string, missing []string) (doneView, error) {
			g, err := mover.LetOldNotesGo.Execute(moving.LetOldNotesGoInput{Project: code, Missing: missing})
			return doneView{Refusal: g.Refusal, Brought: g.Brought, Deleted: g.Deleted}, err
		},
	} {
		mux.HandleFunc("POST /api/notes-place/{project}/"+does, func(w http.ResponseWriter, r *http.Request) {
			// Missing are the notes that the user was shown as going for good.
			var body struct{ Missing []string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				web.Fail(w, http.StatusBadRequest, "this is not a change")
				return
			}
			// The notes folder stays the same meanwhile, and a second press waits.
			page.Changing.Lock()
			defer page.Changing.Unlock()
			code, mover, err := page.MoveNotes(r.PathValue("project"))
			if err != nil {
				fail(w, err)
				return
			}
			done, err := execute(mover, code, body.Missing)
			if err != nil {
				web.Fail(w, http.StatusInternalServerError, brief(err.Error()))
				return
			}
			done.Refusal = brief(done.Refusal)
			web.Send(w, http.StatusOK, done)
		})
	}
}

// brief writes the home directory in what text says as ~.
func brief(text string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return text
	}
	return strings.ReplaceAll(text, home+string(filepath.Separator), "~/")
}
