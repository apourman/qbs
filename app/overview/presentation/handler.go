package presentation

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	past "github.com/apourman/qbs/core/notes/usecases"
	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

//go:embed index.html
var index []byte

// The use cases the page calls.
type (
	// ShowOverview lists all work and notes.
	ShowOverview interface{ Execute() (app.Overview, error) }
	// SearchEverything searches all work and notes.
	SearchEverything interface {
		Execute(query string) (app.Found, error)
	}
	// ReadItem returns one item with its text.
	ReadItem interface {
		Execute(app.ReadItemInput) (overview.Item, error)
	}
	// ReadNote returns one note with its text.
	ReadNote interface {
		Execute(app.ReadNoteInput) (overview.Note, error)
	}
	// ListReleases says what of a project went out, and when.
	ListReleases interface {
		Execute(project string) ([]overview.Release, error)
	}
	// OpenFile opens one file as it is.
	OpenFile interface {
		Execute(app.OpenFileInput) (fs.File, error)
	}
	// RemoveProject takes a project off the list, and changes none of its files.
	RemoveProject interface{ Execute(name string) error }
	// RestoreProject puts it back.
	RestoreProject interface{ Execute(name string) error }
	// ShowSetup says what a new project can use on this computer.
	ShowSetup interface{ Execute() making.Setup }
	// GetGit has qbs use a Git of its own.
	GetGit interface {
		Execute(ctx context.Context) (refusal string)
	}
	// ChooseCodeHome keeps where the code of new projects goes.
	ChooseCodeHome interface {
		Execute(projects.CodeHome) (refusal string, err error)
	}
	// ChangeNotesFolder changes where the notes of new projects go.
	ChangeNotesFolder interface {
		Execute(path string) (refusal string, err error)
	}
	// NameAuthor changes the name and email Git writes on changes.
	NameAuthor interface {
		Execute(projects.Author) (refusal string, err error)
	}
	// ConnectForgejo keeps how to sign in to the user's Forgejo, once it works.
	ConnectForgejo interface {
		Execute(projects.Login) (refusal string, err error)
	}
	// DisconnectForgejo forgets the token of the user's Forgejo.
	DisconnectForgejo interface{ Execute() error }
	// ConnectGitHub lets qbs use the user's GitHub account. Signing them in takes as long
	// as they do.
	ConnectGitHub interface {
		Execute(making.ConnectGitHubInput) (refusal string, err error)
	}
	// DisconnectGitHub makes qbs stop using it.
	DisconnectGitHub interface{ Execute() error }
	// CreateProject makes a project and reports each step.
	CreateProject interface {
		Execute(ctx context.Context, in workflows.CreateProjectInput) workflows.CreatedProject
	}
)

// Page is what the Overview page is wired to.
type Page struct {
	ShowOverview      ShowOverview
	SearchEverything  SearchEverything
	ReadItem          ReadItem
	ReadNote          ReadNote
	ListReleases      ListReleases
	OpenFile          OpenFile
	RemoveProject     RemoveProject
	RestoreProject    RestoreProject
	ShowSetup         ShowSetup
	GetGit            GetGit
	ChooseCodeHome    ChooseCodeHome
	ChangeNotesFolder ChangeNotesFolder
	NameAuthor        NameAuthor
	ConnectForgejo    ConnectForgejo
	DisconnectForgejo DisconnectForgejo
	ConnectGitHub     ConnectGitHub
	DisconnectGitHub  DisconnectGitHub
	CreateProject     CreateProject
	KeepFirstStart    KeepFirstStart
	// SigningIn has one for each agent that somebody can sign in to, the usual one first.
	SigningIn      []*SigningIn
	LookAtOriginal LookAtOriginal
	BringInProject BringInProject
	LookForCopies  LookForCopies
	BringBack      BringBack
	// Changing lets one change to the setup or one new project happen at a time, so a
	// second click finds what the first one made, and the notes folder stays the same
	// while a project is made. ConnectGitHub holds it too.
	Changing sync.Locker
	// MoveNotes returns where the code of project is, and what moves its notes.
	MoveNotes func(project string) (code string, mover NoteMover, err error)
	// Memories returns where the code of project is, and what is about Claude's memories of it.
	Memories func(project string) (code string, keeper MemoryKeeper, err error)
	// Sandboxes is their part of Setup.
	Sandboxes SandboxSetup
	// Forgejo is the part about the one that comes with qbs.
	Forgejo ForgejoSetup
	// Copies is about where each project's code is saved.
	Copies CopySetup
	// Saving is about saving the notes elsewhere.
	Saving NoteSaving
	// EditNotes returns what changes the notes of project, or of overview.Loose.
	EditNotes func(project string) (NoteEditor, error)
	// Versions returns what the notes of project, or of overview.Loose, were, also when they
	// are all gone.
	Versions func(project string) (NoteVersions, error)
	// KeepVersions runs again and again while the page is served.
	KeepVersions  KeepVersions
	ListLostNotes ListLostNotes
	// Lanes serves what the pages show of workers, chats and their numbers, with /api/lanes and all
	// below it, and the page of each project's chat at /chat/<project>.
	Lanes http.Handler
	// OpenLanes runs when the page is served, and CloseLanes before qbs ends or makes way for
	// a newer one. It ends the workers and chats, which run in this process.
	OpenLanes, CloseLanes func()
	// LeavingLanes says that CloseLanes comes soon.
	LeavingLanes func()
	// AtWork says who is at work in the lanes, or "" when nobody is.
	AtWork func() string
	// Board serves the backlog board of project under base, a path ending in a
	// slash that is already stripped from its requests, and links to home unless
	// that is "". It is where items are added and edited.
	Board func(project, base, home string) (http.Handler, error)
}

type projectView struct {
	Name string `json:"name"`
	// Board says whether the project has a backlog board.
	Board bool   `json:"board"`
	About string `json:"about"`
	// CopyHost is where the code is kept besides this computer, or "".
	CopyHost string `json:"copyHost"`
	OnlyHere bool   `json:"onlyHere"`
	// Dir and NotesDir are for people: ~ stands for the home directory.
	Dir      string      `json:"dir"`
	NotesDir string      `json:"notesDir"`
	Places   []placeView `json:"places"`
}

type placeView struct {
	Host string `json:"host"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type savedView struct {
	Folder  string    `json:"folder"`
	At      time.Time `json:"at"`
	Problem string    `json:"problem"`
	Current bool      `json:"current"`
	Old     bool      `json:"old"`
}

type itemView struct {
	Project string `json:"project"`
	ID      string `json:"id"`
	Path    string `json:"path"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Area    string `json:"area"`
	Status  string `json:"status"`
	Created string `json:"created"`
	WaitsOn string `json:"waitsOn,omitempty"`
	// NeedsYou says that a person has to decide what happens to the item.
	NeedsYou bool   `json:"needsYou,omitempty"`
	Text     string `json:"text,omitempty"`
}

type noteView struct {
	Project string        `json:"project"`
	Path    string        `json:"path"`
	Title   string        `json:"title"`
	Kind    overview.Kind `json:"kind"`
	Area    string        `json:"area"`
	Changed time.Time     `json:"changed"`
	Text    string        `json:"text,omitempty"`
}

type releaseView struct {
	Name  string    `json:"name"`
	At    time.Time `json:"at"`
	About string    `json:"about"`
}

type setupView struct {
	Folder string `json:"folder"`
	Notes  string `json:"notes"`
	// NotesNew says that the notes folder is not there yet.
	NotesNew bool `json:"notesNew"`
	// Code is a guess while Chosen is false.
	Code            projects.CodeHome `json:"code"`
	Chosen          bool              `json:"chosen"`
	Forgejo         readyView         `json:"forgejo"`
	GitHub          readyView         `json:"github"`
	Nearby          serverView        `json:"nearby"`
	Author          authorView        `json:"author"`
	GitProblem      string            `json:"gitProblem"`
	SettingsProblem string            `json:"settingsProblem"`
	Bundled         bundledView       `json:"bundled"`
	// FirstStart is "" before somebody new pressed anything, then begun and over.
	FirstStart projects.FirstStart `json:"firstStart"`
	Git        gitView             `json:"git"`
}

// gitView is the Git that qbs runs.
type gitView struct {
	Missing bool `json:"missing"`
	// Brought is the version of qbs's own when that is in use, or "".
	Brought string `json:"brought"`
	Newer   bool   `json:"newer"`
	// Download is how many bytes qbs fetches to bring one, or 0 when it can bring none here.
	Download int64 `json:"download"`
}

// bundledView is how the Forgejo that comes with qbs stands to new projects.
type bundledView struct {
	Possible  bool `json:"possible"`
	Connected bool `json:"connected"`
}

type readyView struct {
	Account  string `json:"account"`
	Problem  string `json:"problem"`
	Broken   bool   `json:"broken"`
	NewToken bool   `json:"newToken"`
	Address  string `json:"address"`
	Missing  bool   `json:"missing"`
	Install  string `json:"install"`
}

type serverView struct {
	Address string `json:"address"`
	Version string `json:"version"`
}

// authorView is also what the page sends to change it.
type authorView struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// newProjectBody is what the New project form sends.
type newProjectBody struct {
	Name       string            `json:"name"`
	About      string            `json:"about"`
	BuiltWith  string            `json:"builtWith"`
	First      []string          `json:"first"`
	Code       projects.CodeHome `json:"code"`
	Copy       bool              `json:"copy"`
	SaveOnline bool              `json:"saveOnline"`
	// SaveOnlineNotOffered says that the form showed no switch for it.
	SaveOnlineNotOffered bool `json:"saveOnlineNotOffered"`
}

// signInView is one line of the answer to signing in to GitHub: the code to type there,
// if one is needed, and last why it did not work, or "".
type signInView struct {
	Code    string  `json:"code,omitempty"`
	Refusal *string `json:"refusal,omitempty"`
}

// createView is one line of the answer to it: a step as it starts and ends, and
// last the project or why it was refused. After a failed step comes nothing.
type createView struct {
	Step    string          `json:"step,omitempty"`
	State   workflows.State `json:"state,omitempty"`
	Text    string          `json:"text,omitempty"`
	Project string          `json:"project,omitempty"`
	Refusal string          `json:"refusal,omitempty"`
}

func viewProject(p app.Listed) projectView {
	places := views(p.Places(), func(p overview.Place) placeView { return placeView(p) })
	return projectView{p.Name, p.Folders["backlog"] != "", p.About, p.CopyHost(), p.OnlyHere(), short(p.Dir), short(p.NotesDir), places}
}

// long is what short made short.
func long(path string) string {
	path = strings.TrimSpace(path)
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || os.IsPathSeparator(rest[0])) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return path
}

// short writes the home directory in path as ~.
func short(path string) string {
	home, err := os.UserHomeDir()
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok && err == nil {
		return "~/" + filepath.ToSlash(rest)
	}
	return path
}

func viewSaved(s overview.Saved) savedView {
	return savedView{short(s.Folder), s.At, s.Problem, s.Current, s.Old}
}

func viewItem(i overview.Item) itemView {
	return itemView{i.Project, i.ID, "backlog/items/" + i.ID + ".md", i.Title, i.Kind, i.Area, i.Status, i.Created, i.WaitsOn, i.NeedsYou(), i.Text}
}

func viewNote(n overview.Note) noteView {
	return noteView{n.Project, n.Path, n.Title, n.Kind, n.Area, n.Changed, n.Text}
}

func views[T, V any](list []T, view func(T) V) []V {
	out := make([]V, len(list))
	for i, one := range list {
		out[i] = view(one)
	}
	return out
}

// Handler serves the page, its JSON API and, under /p/<project>/, each
// project's board. All the page itself can change is the setup, the list of
// projects, which it can add to, and their notes, and where those are.
func Handler(page Page) http.Handler {
	mux := http.NewServeMux()
	web.Assets(mux)
	addNotes(mux, page.EditNotes)
	addMove(mux, page)
	addBring(mux, page)
	addBack(mux, page)
	addMemories(mux, page)
	addForgejo(mux, page.Forgejo, addSandboxes(mux, page.Sandboxes))
	addCopies(mux, page.Copies)
	addVersions(mux, page.Versions)
	addSaving(mux, page.Saving)
	addFirst(mux, page)
	if page.Lanes != nil {
		for _, path := range []string{"GET /lanes.js", "GET /lanes.css", "GET /chat.js", "GET /chat.css", "GET /numbers.js", "GET /numbers.css", "GET /workshop.js", "GET /workshop.css", "GET /chat/", "GET /api/elsewhere", "GET /api/lanes", "/api/lanes/"} {
			mux.Handle(path, page.Lanes)
		}
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	})
	mux.HandleFunc("GET /api/overview", func(w http.ResponseWriter, r *http.Request) {
		all, err := page.ShowOverview.Execute()
		if err != nil {
			fail(w, err)
			return
		}
		problem := ""
		if all.Problem != nil {
			problem = all.Problem.Error()
		}
		// Setup says so when the notes folders cannot be read.
		there := past.ListLostNotesInput{Shown: all.Removed}
		for _, p := range all.Projects {
			if p.Empty {
				there.Empty = append(there.Empty, p.Name)
			} else {
				there.Shown = append(there.Shown, p.Name)
			}
		}
		lost, _ := page.ListLostNotes.Execute(there)
		// One whose notes are gone says so instead.
		all.Projects = slices.DeleteFunc(all.Projects, func(p app.Listed) bool { return slices.Contains(lost, p.Name) })
		web.Send(w, http.StatusOK, map[string]any{
			"lost":     append([]string{}, lost...),
			"projects": views(all.Projects, viewProject),
			"removed":  append([]string{}, all.Removed...),
			"saved":    views(all.Saved, viewSaved),
			"items":    views(all.Items, viewItem),
			"notes":    views(all.Notes, viewNote),
			"loose":    views(all.Loose, viewNote),
			"problem":  problem,
		})
	})
	mux.HandleFunc("GET /api/search", func(w http.ResponseWriter, r *http.Request) {
		found, err := page.SearchEverything.Execute(r.URL.Query().Get("q"))
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, map[string]any{"items": views(found.Items, viewItem), "notes": views(found.Notes, viewNote)})
	})
	mux.HandleFunc("GET /api/items/{project}/{id}", func(w http.ResponseWriter, r *http.Request) {
		item, err := page.ReadItem.Execute(app.ReadItemInput{Project: r.PathValue("project"), ID: r.PathValue("id")})
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, viewItem(item))
	})
	mux.HandleFunc("GET /api/notes/{project}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		note, err := page.ReadNote.Execute(app.ReadNoteInput{Project: r.PathValue("project"), Path: r.PathValue("path")})
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, viewNote(note))
	})
	mux.HandleFunc("GET /api/releases/{project}", func(w http.ResponseWriter, r *http.Request) {
		releases, err := page.ListReleases.Execute(r.PathValue("project"))
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, views(releases, func(r overview.Release) releaseView { return releaseView(r) }))
	})
	mux.HandleFunc("GET /api/setup", func(w http.ResponseWriter, r *http.Request) {
		setup := page.ShowSetup.Execute()
		web.Send(w, http.StatusOK, setupView{
			Folder: short(setup.Folder), Notes: short(setup.Notes), NotesNew: setup.NotesNew,
			Code: setup.Code, Chosen: setup.Chosen, Forgejo: readyView(setup.Forgejo), GitHub: readyView(setup.GitHub), Nearby: serverView(setup.Nearby),
			Author: authorView(setup.Author), Git: gitView(setup.Git), GitProblem: setup.GitProblem, SettingsProblem: setup.SettingsProblem,
			Bundled: bundledView(setup.Bundled), FirstStart: setup.FirstStart,
		})
	})
	// It answers when Git is there. A lock of its own has a second press wait for the first,
	// and leaves the rest of Setup free meanwhile.
	mux.HandleFunc("POST /api/setup/git", change(&sync.Mutex{}, func(struct{}) (string, error) {
		return page.GetGit.Execute(context.Background()), nil
	}))
	mux.HandleFunc("POST /api/setup/code", change(page.Changing, func(body struct{ Code projects.CodeHome }) (string, error) {
		return page.ChooseCodeHome.Execute(body.Code)
	}))
	mux.HandleFunc("POST /api/setup/notes", change(page.Changing, func(body struct{ Folder string }) (string, error) {
		return page.ChangeNotesFolder.Execute(long(body.Folder))
	}))
	mux.HandleFunc("POST /api/setup/author", change(page.Changing, func(body authorView) (string, error) {
		return page.NameAuthor.Execute(projects.Author(body))
	}))
	mux.HandleFunc("POST /api/setup/forgejo", change(page.Changing, func(body struct{ Address, Token string }) (string, error) {
		return page.ConnectForgejo.Execute(projects.Login(body))
	}))
	mux.HandleFunc("POST /api/setup/disconnect-forgejo", change(page.Changing, func(struct{}) (string, error) {
		return "", page.DisconnectForgejo.Execute()
	}))
	mux.HandleFunc("POST /api/setup/github", func(w http.ResponseWriter, r *http.Request) {
		say := lines(w)
		// Read to its end, or a page that goes away would not be noticed.
		_, _ = io.Copy(io.Discard, r.Body)
		refusal, err := page.ConnectGitHub.Execute(making.ConnectGitHubInput{
			Waiting: r.Context(), ShowCode: func(code string) { say(signInView{Code: code}) },
		})
		if err != nil {
			refusal = err.Error()
		}
		say(signInView{Refusal: &refusal})
	})
	mux.HandleFunc("POST /api/setup/disconnect-github", change(page.Changing, func(struct{}) (string, error) {
		return "", page.DisconnectGitHub.Execute()
	}))
	mux.HandleFunc("POST /api/projects", func(w http.ResponseWriter, r *http.Request) {
		var body newProjectBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			web.Fail(w, http.StatusBadRequest, "this is not a project")
			return
		}
		page.Changing.Lock()
		defer page.Changing.Unlock()
		// It goes on when the browser stops listening, since a project is better
		// whole than half made.
		say := lines(w)
		created := page.CreateProject.Execute(context.Background(), workflows.CreateProjectInput{
			Project: projects.NewProject(body),
			Report: func(step workflows.Step) {
				say(createView{Step: step.Name, State: step.State, Text: short(step.Text)})
			},
		})
		if created != (workflows.CreatedProject{}) { // a step that failed said so
			say(createView{Project: created.Name, Refusal: created.Refusal})
		}
	})
	// Each changes one file of its own, so neither waits for a project being made.
	mux.HandleFunc("POST /api/projects/remove", change(&sync.Mutex{}, func(body struct{ Project string }) (string, error) {
		return "", page.RemoveProject.Execute(body.Project)
	}))
	mux.HandleFunc("POST /api/projects/restore", change(&sync.Mutex{}, func(body struct{ Project string }) (string, error) {
		return "", page.RestoreProject.Execute(body.Project)
	}))
	mux.HandleFunc("GET /files/{project}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		file, err := page.OpenFile.Execute(app.OpenFileInput{Project: r.PathValue("project"), Path: r.PathValue("path")})
		if err != nil {
			fail(w, err)
			return
		}
		defer file.Close()
		content, ok := file.(io.ReadSeeker)
		info, err := file.Stat()
		if err != nil || !ok {
			fail(w, errors.Join(err, errors.New("this file cannot be shown")))
			return
		}
		web.Sandbox(w)
		http.ServeContent(w, r, path.Base(info.Name()), info.ModTime(), content)
	})
	mux.HandleFunc("/p/{project}/", func(w http.ResponseWriter, r *http.Request) {
		// The path as the browser wrote it, since the board compares it with its own.
		name, _, _ := strings.Cut(strings.TrimPrefix(r.URL.EscapedPath(), "/p/"), "/")
		home := ""
		if !overview.Hidden(r.PathValue("project")) {
			home = "/?project=" + url.QueryEscape(r.PathValue("project"))
		}
		board, err := page.Board(r.PathValue("project"), "/p/"+name+"/", home)
		if err != nil {
			fail(w, err)
			return
		}
		http.StripPrefix("/p/"+r.PathValue("project"), board).ServeHTTP(w, r)
	})
	return web.LocalOnly(mux)
}

// lines answers with JSON, one line for each call.
func lines(w http.ResponseWriter) func(line any) {
	w.Header().Set("content-type", "application/x-ndjson")
	return func(line any) {
		_ = json.NewEncoder(w).Encode(line)
		_ = http.NewResponseController(w).Flush()
	}
}

// change answers a change to the setup or the list with why it was refused, or "".
func change[T any](changing sync.Locker, execute func(T) (refusal string, err error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body T
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			web.Fail(w, http.StatusBadRequest, "this is not a change")
			return
		}
		changing.Lock()
		defer changing.Unlock()
		refusal, err := execute(body)
		if err != nil {
			web.Fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		web.Send(w, http.StatusOK, map[string]string{"refusal": refusal})
	}
}

func fail(w http.ResponseWriter, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		web.Fail(w, http.StatusNotFound, "not found")
		return
	}
	web.Fail(w, http.StatusInternalServerError, err.Error())
}
