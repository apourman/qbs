package presentation

import (
	"encoding/json"
	"net/http"

	web "github.com/apourman/qbs/app/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// The use cases that bring in a project from elsewhere.
type (
	// LookAtOriginal says what that copies and what stays behind.
	LookAtOriginal interface {
		Execute(making.LookAtOriginalInput) (workflows.LookedAtOriginal, error)
	}
	// BringInProject brings it in and reports each step.
	BringInProject interface {
		Execute(workflows.BringInProjectInput) workflows.BroughtInProject
	}
)

// originalBody is what the page sends about it.
type originalBody struct {
	From  string   `json:"from"`
	Name  string   `json:"name"`
	Paths []string `json:"paths"`
	// Folders are those outside the project that the user said yes to as its notes.
	Folders []string `json:"folders"`
}

// originalView is a project to bring in. Refusal says why it cannot be, and is all there is
// when Name is "".
type originalView struct {
	From      string `json:"from"`
	Name      string `json:"name"`
	Folder    string `json:"folder"`
	OnServer  bool   `json:"onServer"`
	CarriesOn bool   `json:"carriesOn"`
	Refusal   string `json:"refusal"`

	Branch     string         `json:"branch"`
	Branches   int            `json:"branches"`
	Behind     []branchView   `json:"behind"`
	Apart      []branchView   `json:"apart"`
	Server     string         `json:"server"`
	Problem    string         `json:"problem"`
	Unsaved    []string       `json:"unsaved"`
	Stashes    int            `json:"stashes"`
	Loose      int            `json:"loose"`
	Trees      []treeView     `json:"trees"`
	Hooks      []string       `json:"hooks"`
	Settings   []string       `json:"settings"`
	Modules    []string       `json:"modules"`
	Links      int            `json:"links"`
	LargeFiles bool           `json:"largeFiles"`
	Ignored    []ignoredView  `json:"ignored"`
	Notes      map[string]int `json:"notes"`
	NotesBytes int64          `json:"notesBytes"`
	LeadOut    []string       `json:"leadOut"`
	NoMemories bool           `json:"noMemories"`
	SharedWith []string       `json:"sharedWith"`
	Working    bool           `json:"working"`
	Pointed    []pointedView  `json:"pointed"`
}

// pointedView is a folder outside the project that its own files lead to. Folder says yes to it,
// and Shown is how it is read.
type pointedView struct {
	Folder string   `json:"folder"`
	Shown  string   `json:"shown"`
	Kinds  []string `json:"kinds"`
}

type branchView struct {
	Name   string `json:"name"`
	Ahead  int    `json:"ahead"`
	Behind int    `json:"behind"`
	Newer  bool   `json:"newer"`
}

type treeView struct {
	Folder  string `json:"folder"`
	Branch  string `json:"branch"`
	Unsaved int    `json:"unsaved"`
	Loose   int    `json:"loose"`
}

type ignoredView struct {
	Path    string               `json:"path"`
	Files   int                  `json:"files"`
	Bytes   int64                `json:"bytes"`
	Kind    projects.IgnoredKind `json:"kind"`
	Refusal string               `json:"refusal"`
}

// broughtView is the last line of the answer to bringing it in.
type broughtView struct {
	Project string       `json:"project,omitempty"`
	Refusal string       `json:"refusal,omitempty"`
	Behind  []branchView `json:"behind"`
	Apart   []branchView `json:"apart"`
	Server  string       `json:"server"`
	Problem string       `json:"problem"`
	Texts   int          `json:"texts"`
	// Small says how to get the large files that are only pointers, or is "".
	Small  string   `json:"small"`
	Left   []string `json:"left"`
	Stayed []string `json:"stayed"`
}

func viewBranch(b projects.Branch) branchView { return branchView{b.Name, b.Ahead, b.Behind, b.Newer} }

func viewOriginal(found workflows.LookedAtOriginal) originalView {
	code, stays := found.Original, found.Original.Behind
	view := originalView{
		From: short(found.Source.String()), Name: found.Name, Folder: short(found.Folder), OnServer: found.Source.Address != "", CarriesOn: found.CarriesOn, Refusal: brief(found.Refusal),
		Branch: code.Branch, Branches: len(code.Branches), Behind: []branchView{}, Apart: []branchView{}, Server: code.Server.Address, Problem: code.Server.Problem,
		Unsaved: append([]string{}, stays.Unsaved...), Stashes: stays.Stashes, Loose: stays.Loose,
		Trees: views(stays.Trees, func(t projects.Tree) treeView { return treeView{short(t.Folder), t.Branch, t.Unsaved, t.Loose} }),
		Hooks: append([]string{}, stays.Hooks...), Settings: append([]string{}, stays.Settings...), Modules: append([]string{}, code.Modules...),
		Links: code.Links, LargeFiles: code.LargeFiles,
		Ignored: views(code.Ignored, func(i projects.Ignored) ignoredView { return ignoredView(i) }),
		Notes:   found.Notes.Kinds, NotesBytes: found.Notes.Bytes, LeadOut: append([]string{}, found.Notes.LeadOut...),
		NoMemories: found.Notes.ForAll || found.Notes.Unseen, SharedWith: views(found.Notes.Others, short), Working: found.Notes.Working,
		Pointed: views(found.Notes.Pointed, func(f notes.PointedFolder) pointedView { return pointedView{f.Folder, short(f.Folder), f.Kinds} }),
	}
	for _, branch := range code.Branches {
		switch {
		case branch.FromServer():
			view.Behind = append(view.Behind, viewBranch(branch))
		case branch.Apart():
			view.Apart = append(view.Apart, viewBranch(branch))
		}
	}
	return view
}

// addBring adds what brings in a project to mux.
func addBring(mux *http.ServeMux, page Page) {
	read := func(w http.ResponseWriter, r *http.Request) (body originalBody, ok bool) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			web.Fail(w, http.StatusBadRequest, "this is not a project")
			return body, false
		}
		body.From = long(body.From)
		return body, true
	}
	mux.HandleFunc("POST /api/bring/look", func(w http.ResponseWriter, r *http.Request) {
		body, ok := read(w, r)
		if !ok {
			return
		}
		found, err := page.LookAtOriginal.Execute(making.LookAtOriginalInput{From: body.From, Name: body.Name})
		if err != nil {
			web.Fail(w, http.StatusInternalServerError, brief(err.Error()))
			return
		}
		web.Send(w, http.StatusOK, viewOriginal(found))
	})
	mux.HandleFunc("POST /api/bring", func(w http.ResponseWriter, r *http.Request) {
		body, ok := read(w, r)
		if !ok {
			return
		}
		page.Changing.Lock()
		defer page.Changing.Unlock()
		// It goes on when the browser stops listening, as making a project does.
		say := lines(w)
		done := page.BringInProject.Execute(workflows.BringInProjectInput{
			LookAtOriginalInput: making.LookAtOriginalInput{From: body.From, Name: body.Name}, Paths: body.Paths, Folders: body.Folders,
			Report: func(step workflows.Step) {
				say(createView{Step: step.Name, State: step.State, Text: brief(short(step.Text))})
			},
		})
		if done.Name != "" || done.Refusal != "" { // a step that failed said so
			say(broughtView{Project: done.Name, Refusal: brief(done.Refusal), Behind: views(done.Code.Updated, viewBranch), Apart: views(done.Code.Apart, viewBranch),
				Server: done.Code.Server, Problem: done.Code.Problem, Texts: done.Code.Texts, Small: projects.SmallNote(done.Code.Small), Left: append([]string{}, done.Left...), Stayed: views(done.Stayed, short)})
		}
	})
}
