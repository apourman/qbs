package presentation

import (
	"embed"
	"encoding/json"
	"net/http"

	web "github.com/apourman/qbs/app/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	changes "github.com/apourman/qbs/core/notes/usecases"
)

// The parts of the page that change notes, move them and show what they were, and the editor,
// which tools/build-editor.sh makes.
//
//go:embed notes.js move.js versions.js codemirror.js
var scripts embed.FS

// The use cases that change notes.
type (
	// OpenNote opens a note for the user to change.
	OpenNote interface {
		Execute(path string) (changes.OpenedNote, error)
	}
	// SaveNote saves it, unless it changed meanwhile.
	SaveNote interface {
		Execute(changes.SaveNoteInput) (changes.SavedNote, error)
	}
	// CreateNote makes a new note.
	CreateNote interface {
		Execute(changes.CreateNoteInput) (changes.NamedNote, error)
	}
	// RenameNote gives a note another name.
	RenameNote interface {
		Execute(changes.RenameNoteInput) (changes.NamedNote, error)
	}
	// DeleteNote deletes a note.
	DeleteNote interface {
		Execute(changes.DeleteNoteInput) (notes.Refusal, error)
	}
)

// NoteEditor changes the notes of one project.
type NoteEditor struct {
	OpenNote   OpenNote
	SaveNote   SaveNote
	CreateNote CreateNote
	RenameNote RenameNote
	DeleteNote DeleteNote
}

// refusedNote is the status each refusal is sent with, unless it is a bad request.
var refusedNote = map[notes.Refusal]int{
	notes.Missing: http.StatusNotFound,
	notes.Changed: http.StatusConflict,
	notes.Taken:   http.StatusConflict,

	notes.ChangedNow: http.StatusConflict,
	notes.NoSuchPast: http.StatusNotFound,
}

// textView is a note as the user changes it. With Error, it is what the note holds now.
type textView struct {
	Error   notes.Refusal `json:"error,omitempty"`
	Text    string        `json:"text"`
	Version string        `json:"version"`
}

// addNotes adds what changes notes to mux.
func addNotes(mux *http.ServeMux, editor func(project string) (NoteEditor, error)) {
	files := http.FileServerFS(scripts)
	mux.Handle("GET /notes.js", files)
	mux.Handle("GET /move.js", files)
	mux.Handle("GET /codemirror.js", files)
	mux.HandleFunc("GET /api/text/{project}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		to, err := editor(r.PathValue("project"))
		if err != nil {
			fail(w, err)
			return
		}
		note, err := to.OpenNote.Execute(r.PathValue("path"))
		answer(w, http.StatusOK, textView{Text: note.Text, Version: note.Version}, note.Refusal, err)
	})
	mux.HandleFunc("PUT /api/text/{project}/{path...}", editing(editor, func(w http.ResponseWriter, r *http.Request, to NoteEditor, body struct{ Text, Version string }) {
		saved, err := to.SaveNote.Execute(changes.SaveNoteInput{Path: r.PathValue("path"), Text: body.Text, Version: body.Version})
		if err == nil && saved.Refusal == notes.Changed {
			web.Send(w, http.StatusConflict, textView{saved.Refusal, saved.Now.Text, saved.Now.Version})
			return
		}
		answer(w, http.StatusOK, map[string]string{"version": saved.Version}, saved.Refusal, err)
	}))
	mux.HandleFunc("DELETE /api/text/{project}/{path...}", editing(editor, func(w http.ResponseWriter, r *http.Request, to NoteEditor, body struct{ Version string }) {
		refusal, err := to.DeleteNote.Execute(changes.DeleteNoteInput{Path: r.PathValue("path"), Version: body.Version})
		answer(w, http.StatusOK, struct{}{}, refusal, err)
	}))
	mux.HandleFunc("POST /api/new-note/{project}", editing(editor, func(w http.ResponseWriter, _ *http.Request, to NoteEditor, body struct{ Folder, Area, Title string }) {
		made, err := to.CreateNote.Execute(changes.CreateNoteInput(body))
		answer(w, http.StatusCreated, map[string]string{"path": made.Path}, made.Refusal, err)
	}))
	mux.HandleFunc("POST /api/rename-note/{project}/{path...}", editing(editor, func(w http.ResponseWriter, r *http.Request, to NoteEditor, body struct{ Name string }) {
		renamed, err := to.RenameNote.Execute(changes.RenameNoteInput{Path: r.PathValue("path"), Name: body.Name})
		answer(w, http.StatusOK, map[string]string{"path": renamed.Path}, renamed.Refusal, err)
	}))
}

// editing reads what a change needs and has execute make it.
func editing[E, T any](editor func(string) (E, error), execute func(http.ResponseWriter, *http.Request, E, T)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body T
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			web.Fail(w, http.StatusBadRequest, "this is not a change to a note")
			return
		}
		to, err := editor(r.PathValue("project"))
		if err != nil {
			fail(w, err)
			return
		}
		execute(w, r, to, body)
	}
}

// answer sends body with status, or why there is none.
func answer(w http.ResponseWriter, status int, body any, refusal notes.Refusal, err error) {
	switch {
	case err != nil:
		fail(w, err)
	case refusal != "":
		status, ok := refusedNote[refusal]
		if !ok {
			status = http.StatusBadRequest
		}
		web.Fail(w, status, string(refusal))
	default:
		web.Send(w, status, body)
	}
}
