// Package presentation serves what the pages show of a project's workers: on an item what one
// does and made, and on the project's page what workers cannot do for it.
package presentation

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"sync"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

//go:embed lanes.js lanes.css
var files embed.FS

// The use cases about a project's workers.
type (
	// ShowLane says what they do and what they cannot.
	ShowLane interface {
		Execute(ctx context.Context, project lanes.Project) (workers.ShownLane, error)
	}
	// ShowItem says how one item is coming on.
	ShowItem interface {
		Execute(in workers.ShowItemInput) (workers.ShownItem, error)
	}
	// ShowChange shows what a worker changed in a file.
	ShowChange interface {
		Execute(ctx context.Context, in workers.ShowChangeInput) (string, error)
	}
	// CopyWork puts what a worker made in a folder of its own.
	CopyWork interface {
		Execute(ctx context.Context, in workers.CopyWorkInput) (refusal string, err error)
	}
	// StopWorker ends workers.
	StopWorker interface {
		Execute(in workers.StopWorkerInput)
	}
	// TryAgain forgets what workers cannot do.
	TryAgain interface {
		Execute(project lanes.Project) error
	}
	// ClearLane removes the sandboxes of a project.
	ClearLane interface {
		Execute(ctx context.Context, project lanes.Project) error
	}
	// TidyLanes looks after the sandboxes that an earlier qbs left.
	TidyLanes interface {
		Execute(ctx context.Context, folder string) error
	}
	// GiveItemToWorker gives a backlog item to a worker.
	GiveItemToWorker interface {
		Execute(in workflows.GiveItemToWorkerInput) (workflows.GivenItem, error)
	}
	// BuildItem has it built, which takes as long as that does.
	BuildItem interface {
		Execute(in workers.RunWorkerInput) error
	}
	// BringInItem puts what was made in the project.
	BringInItem interface {
		Execute(ctx context.Context, in workers.BringInWorkInput) (lanes.Merged, error)
	}
	// CheckItem takes the user's word that they checked it.
	CheckItem interface {
		Execute(in workers.ConfirmCheckInput) error
	}
)

// Items are the use cases that change the backlog of one project too.
type Items struct {
	GiveItemToWorker GiveItemToWorker
	BuildItem        BuildItem
	BringInItem      BringInItem
	CheckItem        CheckItem
}

// Lanes serves the workers of the projects in a folder.
type Lanes struct {
	// Folder holds the projects.
	Folder string
	// Find returns the project called name, or an error matching fs.ErrNotExist.
	Find func(name string) (lanes.Project, error)
	// Items returns the use cases for the backlog of project.
	Items      func(project lanes.Project) (Items, error)
	ShowLane   ShowLane
	ShowItem   ShowItem
	ShowChange ShowChange
	CopyWork   CopyWork
	StopWorker StopWorker
	TryAgain   TryAgain
	ClearLane  ClearLane
	TidyLanes  TidyLanes
}

type laneView struct {
	Known   bool     `json:"known"`
	Limits  []string `json:"limits"`
	Missing string   `json:"missing"`
	// Refusal is why the project gets no workers, or "".
	Refusal   string       `json:"refusal"`
	Workers   []workerView `json:"workers"`
	Sandboxes int          `json:"sandboxes"`
}

// itemView is what an item shows. Worker is null when there was none.
type itemView struct {
	Limits  []string    `json:"limits"`
	Refusal string      `json:"refusal"`
	Worker  *workerView `json:"worker"`
}

type workerView struct {
	ID      string      `json:"id"`
	Item    string      `json:"item"`
	Title   string      `json:"title"`
	Agent   string      `json:"agent"`
	State   lanes.State `json:"state"`
	Trouble string      `json:"trouble"`
	Help    lanes.Help  `json:"help"`
	Started time.Time   `json:"started"`
	// Seconds is how long it worked, so far or in all.
	Seconds int          `json:"seconds"`
	Steps   []stepView   `json:"steps"`
	Branch  string       `json:"branch"`
	Behind  string       `json:"behind"`
	Made    bool         `json:"made"`
	Changes []changeView `json:"changes"`
	Report  reportView   `json:"report"`
	// Waits says that the item waits for the user's check, and Checked that they made it.
	Waits   bool   `json:"waits"`
	Checked bool   `json:"checked"`
	Brought string `json:"brought"`
	Copy    string `json:"copy"`
}

type stepView struct {
	Said bool   `json:"said"`
	Text string `json:"text"`
}

type changeView struct {
	Path    string           `json:"path"`
	Kind    lanes.ChangeKind `json:"kind"`
	Added   int              `json:"added"`
	Removed int              `json:"removed"`
	// Runs says that it is named like a test or a build script.
	Runs bool `json:"runs"`
}

type reportView struct {
	Summary string   `json:"summary"`
	Checked []string `json:"checked"`
	Left    []string `json:"left"`
	Look    []string `json:"look"`
}

func views[T, V any](list []T, view func(T) V) []V {
	out := make([]V, len(list))
	for i, one := range list {
		out[i] = view(one)
	}
	return out
}

func texts(list []string) []string { return append([]string{}, list...) }

func viewWorker(w lanes.Worker) workerView {
	until := w.Ended
	if w.State == lanes.Working {
		until = time.Now()
	}
	return workerView{
		ID: w.ID, Item: w.Item, Title: w.Title, Agent: w.Agent, State: w.State, Trouble: w.Trouble.Text, Help: w.Trouble.Help,
		Started: w.Started, Seconds: int(max(until.Sub(w.Started), 0).Seconds()),
		Steps:  views(w.Steps, func(s lanes.Step) stepView { return stepView{s.Said, s.Text} }),
		Branch: w.From.Branch, Behind: w.From.Behind, Made: w.Made != "",
		Changes: views(w.Changes, func(c lanes.Change) changeView {
			return changeView{c.Path, c.Kind, c.Added, c.Removed, c.RunsInCheck()}
		}),
		Report: reportView{w.Report.Summary, texts(w.Report.Checked), texts(w.Report.Left), texts(w.Report.Look)},
		Waits:  w.WaitsForCheck(), Checked: w.Checked, Brought: w.Brought.Branch, Copy: w.Copy,
	}
}

// chosen is what the page sends about one worker or item.
type chosen struct{ Worker, Item string }

// Open looks after what an earlier qbs left, while the page is served already.
func (l Lanes) Open() {
	go func() {
		if err := l.TidyLanes.Execute(context.Background(), l.Folder); err != nil {
			log.Print("sandboxes of an earlier qbs: ", err)
		}
	}()
}

// Close ends every worker, and saves what they made.
func (l Lanes) Close() { l.StopWorker.Execute(workers.StopWorkerInput{}) }

// Handler serves /lanes.js, /lanes.css and what they ask for below /api/lanes/.
func (l Lanes) Handler() http.Handler {
	mux := http.NewServeMux()
	served := http.FileServerFS(files)
	mux.Handle("GET /lanes.js", served)
	mux.Handle("GET /lanes.css", served)
	show := func(path string, of func(r *http.Request, project lanes.Project) (any, error)) {
		mux.HandleFunc("GET /api/lanes/{project}"+path, func(w http.ResponseWriter, r *http.Request) {
			project, err := l.Find(r.PathValue("project"))
			var view any
			if err == nil {
				view, err = of(r, project)
			}
			if err != nil {
				fail(w, err)
				return
			}
			web.Send(w, http.StatusOK, view)
		})
	}
	show("", func(r *http.Request, project lanes.Project) (any, error) {
		shown, err := l.ShowLane.Execute(r.Context(), project)
		return laneView{shown.Lane.Known, texts(shown.Lane.Limits), shown.Lane.Missing, shown.Lane.Refusal(), views(shown.Workers, func(w lanes.Worker) workerView {
			view := viewWorker(w)
			view.Steps, view.Changes = []stepView{}, []changeView{} // a list of workers shows neither
			return view
		}), shown.Sandboxes}, err
	})
	show("/items/{item}", func(r *http.Request, project lanes.Project) (any, error) {
		shown, err := l.ShowItem.Execute(workers.ShowItemInput{Project: project, Item: r.PathValue("item")})
		view := itemView{Limits: texts(shown.Lane.Limits), Refusal: shown.Lane.Refusal()}
		if shown.Worker.ID != "" {
			worker := viewWorker(shown.Worker)
			view.Worker = &worker
		}
		return view, err
	})
	show("/workers/{worker}/change", func(r *http.Request, project lanes.Project) (any, error) {
		text, err := l.ShowChange.Execute(r.Context(), workers.ShowChangeInput{Project: project, ID: r.PathValue("worker"), Path: r.URL.Query().Get("path")})
		return map[string]string{"text": text}, err
	})
	// What the user does with a worker happens one at a time, so a second click finds what the
	// first one did. Each goes on when the page is closed.
	var turn sync.Mutex
	do := func(path string, of func(ctx context.Context, project lanes.Project, what chosen) (any, error)) {
		mux.HandleFunc("POST /api/lanes/{project}/"+path, func(w http.ResponseWriter, r *http.Request) {
			var what chosen
			if err := json.NewDecoder(r.Body).Decode(&what); err != nil {
				web.Fail(w, http.StatusBadRequest, "this is not a change")
				return
			}
			project, err := l.Find(r.PathValue("project"))
			var said any
			if err == nil {
				turn.Lock()
				defer turn.Unlock()
				said, err = of(context.WithoutCancel(r.Context()), project, what)
			}
			if err != nil {
				fail(w, err)
				return
			}
			web.Send(w, http.StatusOK, said)
		})
	}
	refused := func(refusal string) map[string]string { return map[string]string{"refusal": refusal} }
	do("give", func(_ context.Context, project lanes.Project, what chosen) (any, error) {
		items, err := l.Items(project)
		if err != nil {
			return nil, err
		}
		given, err := items.GiveItemToWorker.Execute(workflows.GiveItemToWorkerInput{Project: project, Item: what.Item})
		if given.Worker != "" {
			go func() {
				if err := items.BuildItem.Execute(workers.RunWorkerInput{Project: project, ID: given.Worker}); err != nil {
					log.Print("a worker: ", err)
				}
			}()
		}
		return refused(given.Refusal), err
	})
	do("bring-in", func(ctx context.Context, project lanes.Project, what chosen) (any, error) {
		items, err := l.Items(project)
		if err != nil {
			return nil, err
		}
		merged, err := items.BringInItem.Execute(ctx, workers.BringInWorkInput{Project: project, ID: what.Worker})
		return map[string]any{"refusal": merged.Refusal, "clash": texts(merged.Clash), "unsaved": texts(merged.Unsaved)}, err
	})
	do("checked", func(_ context.Context, project lanes.Project, what chosen) (any, error) {
		items, err := l.Items(project)
		if err != nil {
			return nil, err
		}
		return refused(""), items.CheckItem.Execute(workers.ConfirmCheckInput{Project: project, ID: what.Worker})
	})
	do("copy", func(ctx context.Context, project lanes.Project, what chosen) (any, error) {
		refusal, err := l.CopyWork.Execute(ctx, workers.CopyWorkInput{Project: project, ID: what.Worker})
		return refused(refusal), err
	})
	do("try-again", func(_ context.Context, project lanes.Project, _ chosen) (any, error) {
		return refused(""), l.TryAgain.Execute(project)
	})
	do("clear", func(ctx context.Context, project lanes.Project, _ chosen) (any, error) {
		return refused(""), l.ClearLane.Execute(ctx, project)
	})
	// Stopping waits for no other of them.
	mux.HandleFunc("POST /api/lanes/{project}/stop", func(w http.ResponseWriter, r *http.Request) {
		var what chosen
		project, err := l.Find(r.PathValue("project"))
		if err != nil {
			fail(w, err)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&what); err != nil || what.Worker == "" {
			web.Fail(w, http.StatusBadRequest, "this names no worker")
			return
		}
		l.StopWorker.Execute(workers.StopWorkerInput{Project: project, ID: what.Worker})
		web.Send(w, http.StatusOK, refused(""))
	})
	return mux
}

func fail(w http.ResponseWriter, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		web.Fail(w, http.StatusNotFound, "not found")
		return
	}
	web.Fail(w, http.StatusInternalServerError, err.Error())
}
