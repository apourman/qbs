package presentation

import (
	"cmp"
	"context"
	_ "embed"
	"net/http"
	"sync"

	web "github.com/apourman/qbs/app/shared/presentation"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
)

//go:embed copies.js
var copiesScript []byte

// The use cases about where a project's code is saved.
type (
	// ShowCopies says where it is, and how the copies are.
	ShowCopies interface {
		Execute(dir string) (making.ShownCopies, error)
	}
	// SaveInForgejo saves it in Forgejo, with the one that comes with qbs started if need be.
	SaveInForgejo interface {
		Execute(ctx context.Context, in making.SaveProjectInput) (making.SavedProject, error)
	}
	// CopyCode switches the copy on GitHub on, and sends what it lacks.
	CopyCode interface {
		Execute(in making.CopyCodeInput) (projects.Repository, error)
	}
	// StopCopy switches it off.
	StopCopy interface{ Execute(dir string) error }
	// SendBroughtWork sends what was brought into projects to Forgejo. It runs again and again.
	SendBroughtWork interface {
		Execute(leaving func() bool) error
	}
)

// CopySetup is what a project's page is wired to about its copies.
type CopySetup struct {
	// Project returns the code folder of a project on Home, and what its README says it is.
	Project         func(name string) (dir, about string, err error)
	ShowCopies      ShowCopies
	SaveInForgejo   SaveInForgejo
	CopyCode        CopyCode
	StopCopy        StopCopy
	SendBroughtWork SendBroughtWork
}

type copiesView struct {
	// In is where the code is saved, as ShownCopies says.
	In      making.Where `json:"in"`
	Qbs     bool         `json:"qbs"`
	Unsent  int          `json:"unsent"`
	Problem string       `json:"problem"`
	// Doing says how it is being saved now, or is "". The page asks again then.
	Doing string `json:"doing"`
	// Left says which large files Forgejo lacks, or is "", and Send that Save now may send some.
	Left string `json:"left"`
	Send bool   `json:"send"`
	// Unreachable says why Forgejo could not be asked, or is "".
	Unreachable string         `json:"unreachable"`
	Copy        gitHubCopyView `json:"copy"`
}

type gitHubCopyView struct {
	On        bool   `json:"on"`
	To        string `json:"to"`
	URL       string `json:"url"`
	Failed    string `json:"failed"`
	Behind    bool   `json:"behind"`
	Public    bool   `json:"public"`
	NoLarge   int    `json:"noLarge"`
	Unchecked string `json:"unchecked"`
}

// addCopies adds what a project's page shows of its copies to mux. changing is held by what
// changes one, since two at once could make a repository twice.
func addCopies(mux *http.ServeMux, setup CopySetup) {
	mux.HandleFunc("GET /copies.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("content-type", "text/javascript; charset=utf-8")
		_, _ = w.Write(copiesScript)
	})
	changing := &sync.Mutex{}
	of := func(w http.ResponseWriter, r *http.Request) (dir, about string, ok bool) {
		dir, about, err := setup.Project(r.PathValue("project"))
		if err != nil {
			fail(w, err)
		}
		return dir, about, err == nil
	}
	mux.HandleFunc("GET /api/copies/{project}", func(w http.ResponseWriter, r *http.Request) {
		dir, _, ok := of(w, r)
		if !ok {
			return
		}
		shown, err := setup.ShowCopies.Execute(dir)
		if err != nil {
			fail(w, err)
			return
		}
		view := copiesView{In: shown.In, Qbs: shown.Qbs, Unsent: shown.Unsent, Problem: shown.Problem, Unreachable: shown.Unreachable, Doing: shown.Doing, Left: shown.Left.Note(), Send: shown.Left.Here > 0 && shown.Left.Why == "", Copy: gitHubCopyView{
			On: shown.Copy.On, NoLarge: shown.Copy.NoLarge, To: shown.Copy.To, Failed: shown.Copy.Failed, Behind: shown.Copy.Behind, Public: shown.Copy.Public, Unchecked: shown.Copy.Unchecked,
		}}
		if shown.Copy.To != "" {
			view.Copy.URL = "https://github.com/" + shown.Copy.To
		}
		web.Send(w, http.StatusOK, view)
	})
	// act answers with why what was asked was not done, or "". Like making a project it goes
	// on when the page is closed.
	act := func(pattern string, do func(name, dir, about string) (string, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			dir, about, ok := of(w, r)
			if !ok {
				return
			}
			change(changing, func(struct{}) (string, error) {
				refusal, err := do(r.PathValue("project"), dir, about)
				if err != nil {
					refusal = err.Error()
				}
				return short(refusal), nil
			})(w, r)
		})
	}
	act("POST /api/copies/{project}/save", func(_, dir, about string) (string, error) {
		saved, err := setup.SaveInForgejo.Execute(context.Background(), making.SaveProjectInput{Dir: dir, About: about, Report: func(string) {}})
		return cmp.Or(saved.Refusal, saved.Left.Why), err // the page asks what else is left
	})
	act("POST /api/copies/{project}/copy", func(name, dir, about string) (string, error) {
		_, err := setup.CopyCode.Execute(making.CopyCodeInput{HostCodeInput: making.HostCodeInput{Project: projects.NewProject{Name: name, About: about}, Dir: dir}})
		return "", err
	})
	act("POST /api/copies/{project}/stop", func(_, dir, _ string) (string, error) {
		return "", setup.StopCopy.Execute(dir)
	})
}
