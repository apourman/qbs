package presentation

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	projects "github.com/apourman/qbs/core/projects/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// The use cases that bring projects and notes back from their copies.
type (
	// LookForCopies says what has one. It asks the user's servers.
	LookForCopies interface {
		Execute(ctx context.Context, repository string) (workflows.CopiesThere, error)
	}
	// BringBack brings one project back, or the notes of none, and reports each step.
	BringBack interface {
		Execute(context.Context, workflows.BringBackInput) workflows.BroughtBack
	}
)

// copiesThereView is what there is.
type copiesThereView struct {
	Servers  []copyServerView   `json:"servers"`
	Projects []projectThereView `json:"projects"`
}

type copyServerView struct {
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
	Problem   string `json:"problem"`
	// Notes is the repository with the notes, or "".
	Notes string `json:"notes"`
}

type projectThereView struct {
	// Name is "" for the notes of no project.
	Name    string           `json:"name"`
	Server  string           `json:"server"`
	Address string           `json:"address"`
	Here    bool             `json:"here"`
	Notes   []notesThereView `json:"notes"`
}

type notesThereView struct {
	Place      notes.SavingPlace `json:"place"`
	Repository string            `json:"repository"`
	Branch     string            `json:"branch"`
	Saved      time.Time         `json:"saved"`
	Here       bool              `json:"here"`
}

// backBody is what the page sends to bring one back.
type backBody struct {
	Name       string            `json:"name"`
	Address    string            `json:"address"`
	Here       bool              `json:"here"`
	Place      notes.SavingPlace `json:"place"`
	Repository string            `json:"repository"`
	Branch     string            `json:"branch"`
	Home       bool              `json:"home"`
}

// backView is the last line of the answer to that.
type backView struct {
	Done    bool     `json:"done"`
	Project string   `json:"project"`
	Refusal string   `json:"refusal"`
	Kept    []string `json:"kept"`
	Unfit   []string `json:"unfit"`
	// Later says that the earlier versions of the notes stayed online.
	Later bool `json:"later"`
	// Large says which large files are not here or not in Forgejo, a sentence or more each.
	Large []string `json:"large"`
}

func viewCopies(there workflows.CopiesThere) copiesThereView {
	view := copiesThereView{Servers: []copyServerView{}, Projects: []projectThereView{}}
	for _, server := range there.Servers {
		view.Servers = append(view.Servers, copyServerView{Name: server.Server, Connected: server.Connected, Problem: server.Problem, Notes: server.Notes})
	}
	for _, p := range there.Projects {
		view.Projects = append(view.Projects, projectThereView{p.Name, p.Server, p.Address, p.Here, views(p.Notes, func(n workflows.NotesOfProject) notesThereView {
			return notesThereView{n.Place, n.Repository, n.Name, n.At, n.Here}
		})})
	}
	return view
}

// addBack adds what brings projects and notes back to mux.
func addBack(mux *http.ServeMux, page Page) {
	mux.HandleFunc("POST /api/back/look", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Repository string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			web.Fail(w, http.StatusBadRequest, "this is not a repository")
			return
		}
		there, err := page.LookForCopies.Execute(r.Context(), body.Repository)
		if err != nil {
			web.Fail(w, http.StatusInternalServerError, brief(err.Error()))
			return
		}
		web.Send(w, http.StatusOK, viewCopies(there))
	})
	mux.HandleFunc("POST /api/back", func(w http.ResponseWriter, r *http.Request) {
		var body backBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			web.Fail(w, http.StatusBadRequest, "this is not a project")
			return
		}
		page.Changing.Lock()
		defer page.Changing.Unlock()
		say := lines(w) // it goes on when the browser stops listening, as bringing one in does
		done := page.BringBack.Execute(context.Background(), workflows.BringBackInput{
			Name: body.Name, Address: body.Address, Here: body.Here, Place: body.Place, Repository: body.Repository, Branch: body.Branch, Home: body.Home,
			Report: func(step workflows.Step) {
				say(createView{Step: step.Name, State: step.State, Text: brief(short(step.Text))})
			},
		})
		say(backView{done.Done, done.Name, brief(done.Refusal), append([]string{}, done.Notes.Kept...), append([]string{}, done.Notes.Unfit...), done.Notes.Commit != "" && !done.Notes.Versions,
			slices.DeleteFunc([]string{projects.SmallNote(done.Small), done.Left.Note()}, func(note string) bool { return note == "" })})
	})
}
