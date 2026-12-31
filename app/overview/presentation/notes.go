package presentation

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	web "github.com/apourman/qbs/app/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	changes "github.com/apourman/qbs/core/notes/usecases"
	overview "github.com/apourman/qbs/core/overview/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// The parts of the page that change notes, move them and show what they were, and the editor,
// which tools/build-editor.sh makes.
//
//go:embed home.js notes.js move.js bring.js back.js memories.js versions.js codemirror.js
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
	// MoveNote gives a note of no project to one.
	MoveNote interface {
		Execute(changes.MoveNoteInput) (changes.NamedNote, error)
	}
	// MakeItemOfNote makes it into an item of a project's backlog.
	MakeItemOfNote interface {
		Execute(workflows.MakeItemOfNoteInput) (workflows.MadeItem, error)
	}
)

// NoteEditor changes the notes of one project, or of overview.Loose. MoveNote and
// MakeItemOfNote take a loose note to the project, so overview.Loose has neither.
type NoteEditor struct {
	OpenNote       OpenNote
	SaveNote       SaveNote
	CreateNote     CreateNote
	RenameNote     RenameNote
	DeleteNote     DeleteNote
	MoveNote       MoveNote
	MakeItemOfNote MakeItemOfNote
}

// inCore is path as the use cases take it. The page names a loose note by its path in the
// notes folder, and they by one that begins with notes.Loose.
func inCore(project, path string) string {
	if project == overview.Loose {
		return notes.Loose + "/" + path
	}
	return path
}

// onPage is what inCore was made from.
func onPage(project, path string) string {
	if project == overview.Loose {
		return strings.TrimPrefix(path, notes.Loose+"/")
	}
	return path
}

// noteOf is the note that r names, as the use cases take it.
func noteOf(r *http.Request) string { return inCore(r.PathValue("project"), r.PathValue("path")) }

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
	mux.Handle("GET /home.js", files)
	mux.Handle("GET /notes.js", files)
	mux.Handle("GET /move.js", files)
	mux.Handle("GET /bring.js", files)
	mux.Handle("GET /back.js", files)
	mux.Handle("GET /codemirror.js", files)
	mux.HandleFunc("GET /api/text/{project}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		to, err := editor(r.PathValue("project"))
		if err != nil {
			fail(w, err)
			return
		}
		note, err := to.OpenNote.Execute(noteOf(r))
		answer(w, http.StatusOK, textView{Text: note.Text, Version: note.Version}, note.Refusal, err)
	})
	mux.HandleFunc("PUT /api/text/{project}/{path...}", editing(editor, func(w http.ResponseWriter, r *http.Request, to NoteEditor, body struct{ Text, Version string }) {
		saved, err := to.SaveNote.Execute(changes.SaveNoteInput{Path: noteOf(r), Text: body.Text, Version: body.Version})
		if err == nil && saved.Refusal == notes.Changed {
			web.Send(w, http.StatusConflict, textView{saved.Refusal, saved.Now.Text, saved.Now.Version})
			return
		}
		answer(w, http.StatusOK, map[string]string{"version": saved.Version}, saved.Refusal, err)
	}))
	mux.HandleFunc("DELETE /api/text/{project}/{path...}", editing(editor, func(w http.ResponseWriter, r *http.Request, to NoteEditor, body struct{ Version string }) {
		refusal, err := to.DeleteNote.Execute(changes.DeleteNoteInput{Path: noteOf(r), Version: body.Version})
		answer(w, http.StatusOK, struct{}{}, refusal, err)
	}))
	mux.HandleFunc("POST /api/new-note/{project}", editing(editor, func(w http.ResponseWriter, r *http.Request, to NoteEditor, body struct{ Folder, Area, Title string }) {
		made, err := to.CreateNote.Execute(changes.CreateNoteInput(body))
		answer(w, http.StatusCreated, map[string]string{"path": onPage(r.PathValue("project"), made.Path)}, made.Refusal, err)
	}))
	mux.HandleFunc("POST /api/rename-note/{project}/{path...}", editing(editor, func(w http.ResponseWriter, r *http.Request, to NoteEditor, body struct{ Name string }) {
		renamed, err := to.RenameNote.Execute(changes.RenameNoteInput{Path: noteOf(r), Name: body.Name})
		answer(w, http.StatusOK, map[string]string{"path": onPage(r.PathValue("project"), renamed.Path)}, renamed.Refusal, err)
	}))
	// {project} is where the loose note at {path...} goes.
	mux.HandleFunc("POST /api/move-note/{project}/{path...}", editing(editor, func(w http.ResponseWriter, r *http.Request, to NoteEditor, body struct{ Folder string }) {
		if to.MoveNote == nil {
			fail(w, fs.ErrNotExist)
			return
		}
		moved, err := to.MoveNote.Execute(changes.MoveNoteInput{Path: inCore(overview.Loose, r.PathValue("path")), Folder: body.Folder})
		answer(w, http.StatusOK, map[string]string{"path": moved.Path}, moved.Refusal, err)
	}))
	mux.HandleFunc("POST /api/item-of-note/{project}/{path...}", editing(editor, func(w http.ResponseWriter, r *http.Request, to NoteEditor, _ struct{}) {
		if to.MakeItemOfNote == nil {
			fail(w, fs.ErrNotExist)
			return
		}
		made, err := to.MakeItemOfNote.Execute(workflows.MakeItemOfNoteInput{Path: inCore(overview.Loose, r.PathValue("path"))})
		answer(w, http.StatusCreated, map[string]any{"id": made.ID, "kept": made.Kept}, notes.Refusal(made.Refusal), err)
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
