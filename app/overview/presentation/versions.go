package presentation

import (
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	past "github.com/apourman/qbs/core/notes/usecases"
)

// The use cases for what notes were.
type (
	// KeepVersions takes in what changed in the notes of every project.
	KeepVersions interface {
		Execute(leaving func() bool) error
	}
	// ListLostNotes names the projects that are not shown, since all their notes are gone, and
	// could come back.
	ListLostNotes interface {
		Execute(past.ListLostNotesInput) ([]string, error)
	}
	// ListVersions lists what a note was.
	ListVersions interface {
		Execute(path string) (past.Versions, error)
	}
	// ReadVersion returns the text of a version.
	ReadVersion interface {
		Execute(id string) (string, notes.Refusal, error)
	}
	// CompareVersions shows what makes one version of another.
	CompareVersions interface {
		Execute(past.CompareVersionsInput) ([]notes.Change, notes.Refusal, error)
	}
	// BringBackNote makes a note what it was.
	BringBackNote interface {
		Execute(past.BringBackNoteInput) (past.BroughtBack, error)
	}
	// ListDeletedNotes lists the notes that are gone, and the files that are too big to keep.
	ListDeletedNotes interface {
		Execute() (past.DeletedNotes, error)
	}
)

// NoteVersions shows what the notes of one project were, or of overview.Loose, and brings
// that back.
type NoteVersions struct {
	ListVersions     ListVersions
	ReadVersion      ReadVersion
	CompareVersions  CompareVersions
	BringBackNote    BringBackNote
	ListDeletedNotes ListDeletedNotes
}

const (
	firstLook = 5 * time.Second // after the start, which is busy with the page
	eachLook  = time.Minute
	// eachSend is short, since work that was brought in is to be in Forgejo within a minute.
	eachSend = 20 * time.Second
	// longestSendRest keeps that after a long send.
	longestSendRest = 40 * time.Second
)

// watch does what comes round again for as long as qbs runs, such as keeping versions of what
// anybody changes in the notes, but not while another qbs is in its place, since qbs leaves the
// watch for that long too. Git goes on writing when qbs ends under it, so qbs must leave the
// watch before it ends.
type watch struct {
	// looking is held while a round runs, so whoever holds it cuts none off half-way.
	looking sync.Mutex
	leaving atomic.Bool
}

// leave returns once no round runs, and none is begun after it.
func (n *watch) leave() {
	n.leaving.Store(true)
	n.looking.Lock()
}

// stays has the watch go on, after a leave that came to nothing.
func (n *watch) stays() {
	n.leaving.Store(false)
	n.looking.Unlock()
}

// run does round each time each has passed, and says what failed when it is new. After a slow
// round it rests longer, but no longer than most, unless that is 0.
func (n *watch) run(round func(leaving func() bool) error, each, most time.Duration, failed string) {
	said := ""
	for wait := firstLook; ; {
		time.Sleep(wait)
		n.looking.Lock()
		since := time.Now()
		problem := ""
		if err := round(n.leaving.Load); err != nil {
			problem = err.Error()
		}
		n.looking.Unlock()
		if problem != "" && problem != said {
			log.Print(failed, ": ", problem)
		}
		said = problem
		// A slow disk, such as one of Windows seen from WSL, gets more rest.
		wait = max(each, 10*time.Since(since))
		if most > 0 {
			wait = min(wait, most)
		}
	}
}

type pastView struct {
	// ID is "" when the note was gone.
	ID   string    `json:"id"`
	Path string    `json:"path"`
	At   time.Time `json:"at"`
}

type largeView struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type changeView struct {
	Kind notes.ChangeKind `json:"kind"`
	Text string           `json:"text"`
}

// addVersions adds what shows and brings back versions to mux.
func addVersions(mux *http.ServeMux, of func(project string) (NoteVersions, error)) {
	mux.Handle("GET /versions.js", http.FileServerFS(scripts))
	show := func(execute func(w http.ResponseWriter, r *http.Request, project NoteVersions)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			project, err := of(r.PathValue("project"))
			if err != nil {
				fail(w, err)
				return
			}
			execute(w, r, project)
		}
	}
	mux.HandleFunc("GET /api/versions/{project}/{path...}", show(func(w http.ResponseWriter, r *http.Request, project NoteVersions) {
		versions, err := project.ListVersions.Execute(noteOf(r))
		answer(w, http.StatusOK, map[string]any{
			"versions": views(versions.List, func(p notes.Past) pastView { return pastView{p.ID, onPage(r.PathValue("project"), p.Path), p.At} }), "refusal": versions.Refusal,
		}, "", err)
	}))
	mux.HandleFunc("GET /api/version/{project}/{id}", show(func(w http.ResponseWriter, r *http.Request, project NoteVersions) {
		text, refusal, err := project.ReadVersion.Execute(r.PathValue("id"))
		answer(w, http.StatusOK, map[string]string{"text": text}, refusal, err)
	}))
	mux.HandleFunc("GET /api/version-changes/{project}", show(func(w http.ResponseWriter, r *http.Request, project NoteVersions) {
		between := past.CompareVersionsInput{From: r.URL.Query().Get("from"), To: r.URL.Query().Get("to")}
		changes, refusal, err := project.CompareVersions.Execute(between)
		answer(w, http.StatusOK, map[string]any{"changes": views(changes, func(c notes.Change) changeView { return changeView(c) })}, refusal, err)
	}))
	mux.HandleFunc("GET /api/deleted-notes/{project}", show(func(w http.ResponseWriter, r *http.Request, project NoteVersions) {
		deleted, err := project.ListDeletedNotes.Execute()
		answer(w, http.StatusOK, map[string]any{
			"deleted": views(deleted.List, func(d notes.Deleted) pastView { return pastView{d.ID, onPage(r.PathValue("project"), d.Path), d.At} }),
			"large":   views(deleted.Large, func(l notes.Large) largeView { return largeView{onPage(r.PathValue("project"), l.Path), l.Size} }),
		}, "", err)
	}))
	mux.HandleFunc("POST /api/bring-back/{project}/{path...}", editing(of, func(w http.ResponseWriter, r *http.Request, project NoteVersions, body struct{ Version string }) {
		brought, err := project.BringBackNote.Execute(past.BringBackNoteInput{Path: noteOf(r), Version: body.Version})
		answer(w, http.StatusOK, map[string]string{"was": brought.Was}, brought.Refusal, err)
	}))
}
