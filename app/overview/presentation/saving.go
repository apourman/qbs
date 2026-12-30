package presentation

import (
	_ "embed"
	"log"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	saving "github.com/apourman/qbs/core/notes/usecases"
	overview "github.com/apourman/qbs/core/overview/domain"
)

//go:embed saving.js
var savingScript []byte

// The use cases for saving the notes in Forgejo and on GitHub.
type (
	// SaveNotes saves what changed. It runs again and again while the page is served.
	SaveNotes interface{ Execute() error }
	// ShowSaving says how that goes.
	ShowSaving interface {
		Execute() (saving.ShownSaving, error)
	}
	// TurnOnSaving has the notes saved in one place.
	TurnOnSaving interface {
		Execute(saving.TurnOnSavingInput) (notes.Refusal, error)
	}
	// TurnOffSaving stops that.
	TurnOffSaving interface {
		Execute(notes.SavingPlace) (notes.Refusal, error)
	}
	// ChooseOnline says whether a project's notes may leave this computer.
	ChooseOnline interface {
		Execute(saving.ChooseOnlineInput) (notes.Refusal, error)
	}
	// SettleLeftOut says what happens to a file that was not saved.
	SettleLeftOut interface {
		Execute(saving.SettleLeftOutInput) (notes.Refusal, error)
	}
	// BeginSavingAgain goes on where somebody deleted or changed what was saved.
	BeginSavingAgain interface {
		Execute(notes.SavingPlace) (notes.Refusal, error)
	}
)

// NoteSaving is what the page about saving the notes is wired to.
type NoteSaving struct {
	SaveNotes        SaveNotes
	ShowSaving       ShowSaving
	TurnOnSaving     TurnOnSaving
	TurnOffSaving    TurnOffSaving
	ChooseOnline     ChooseOnline
	SettleLeftOut    SettleLeftOut
	BeginSavingAgain BeginSavingAgain
	// soon has watch save now, or is nil while no page is served.
	soon chan struct{}
}

const (
	eachSave = 2 * time.Minute
	// afterFailure is longer, so that a server is not asked in vain all the time.
	afterFailure = 5 * time.Minute
)

// watch saves the notes for as long as qbs runs, a while after versions are kept, but not while
// another qbs is in its place.
func (s NoteSaving) watch(replaced *atomic.Bool) {
	said := ""
	wait := 3 * firstLook // so that the Forgejo that comes with qbs can start first
	for {
		select {
		case <-time.After(wait):
		case <-s.soon:
		}
		if replaced.Load() {
			continue
		}
		problem := ""
		wait = eachSave
		if err := s.SaveNotes.Execute(); err != nil {
			problem, wait = err.Error(), afterFailure
		}
		if problem != "" && problem != said {
			log.Print("some notes are not saved: ", problem)
		}
		said = problem
	}
}

// now has watch save at once.
func (s NoteSaving) now() {
	select {
	case s.soon <- struct{}{}:
	default: // it is about to, or nobody watches
	}
}

type savingView struct {
	Places   []placeOfNotesView `json:"places"`
	Projects []copyView         `json:"projects"`
	// Problem says why nothing is known, or is "".
	Problem string `json:"problem"`
}

type placeOfNotesView struct {
	Place notes.SavingPlace `json:"place"`
	// Connected is the server that is, or "", and Here says that it is on this computer.
	Connected string `json:"connected"`
	Here      bool   `json:"here"`
	On        bool   `json:"on"`
	// Off says that the user turned it off.
	Off        bool   `json:"off"`
	Repository string `json:"repository"`
	// URL is the page of Repository, or "".
	URL string `json:"url"`
	// Saved is when something last arrived, or null.
	Saved     *time.Time `json:"saved"`
	Problem   string     `json:"problem"`
	Since     *time.Time `json:"since"`
	Attention bool       `json:"attention"`
	// Again says that the user can have qbs begin again.
	Again bool `json:"again"`
}

type copyView struct {
	// Project is overview.Loose for the notes of no project.
	Project string          `json:"project"`
	Online  notes.Choice    `json:"online"`
	LeftOut []leftOutView   `json:"leftOut"`
	Large   []largeHereView `json:"large"`
	Sent    []sentView      `json:"sent"`
}

type largeHereView struct {
	largeView
	Folder string `json:"folder"`
}

type leftOutView struct {
	Path   string `json:"path"`
	ID     string `json:"id"`
	Chosen bool   `json:"chosen"`
	Closed bool   `json:"closed"`
	// Behind says that the file is not the project's own, by a link.
	Behind bool          `json:"behind"`
	Found  []findingView `json:"found"`
}

type findingView struct {
	What string `json:"what"`
	Line int    `json:"line"`
}

type sentView struct {
	Place  notes.SavingPlace `json:"place"`
	Branch string            `json:"branch"`
	At     time.Time         `json:"at"`
	URL    string            `json:"url"`
}

// projectOnPage is project as the page names it, and projectOfNotes that as the use cases do.
func projectOnPage(project string) string {
	if project == "" {
		return overview.Loose
	}
	return project
}

func projectOfNotes(project string) string {
	if project == overview.Loose {
		return ""
	}
	return project
}

// when is t, or nil for never.
func when(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func viewSaving(shown saving.ShownSaving) savingView {
	return savingView{
		Places: views(shown.Places, func(p saving.ShownPlace) placeOfNotesView {
			view := placeOfNotesView{
				Place: p.Place, Connected: p.Connected, Here: p.Here, On: p.On, Off: p.Off, Repository: p.Repository,
				Saved: when(p.Saved), Problem: p.Problem, Since: when(p.Since), Attention: p.Attention, Again: p.CanBeginAgain(),
			}
			if p.Repository != "" {
				view.URL = p.Server + "/" + p.Repository
			}
			return view
		}),
		Projects: views(shown.Projects, func(c saving.ShownCopy) copyView {
			project := projectOnPage(c.Project)
			view := copyView{Project: project, Online: c.Choice, Sent: []sentView{}}
			view.Large = views(c.Large, func(l saving.ShownLarge) largeHereView {
				return largeHereView{largeView{onPage(project, l.Path), l.Size}, short(l.Folder)}
			})
			view.LeftOut = views(c.LeftOut, func(l notes.LeftOut) leftOutView {
				one := leftOutView{Path: onPage(project, l.Path), ID: l.ID, Chosen: l.Chosen}
				one.Found = views(l.Found, func(f notes.Finding) findingView { return findingView{f.What, f.Line} })
				one.Closed = len(l.Found) == 1 && l.Found[0].What == notes.Closed
				one.Behind = slices.ContainsFunc(l.Found, func(f notes.Finding) bool { return f.What == notes.Behind })
				return one
			})
			for _, place := range notes.SavingPlaces {
				if sent, ok := c.Sent[place]; ok {
					at := sent.Server + "/" + sent.Repository + map[notes.SavingPlace]string{notes.InForgejo: "/src/branch/", notes.OnGitHub: "/tree/"}[place] + url.PathEscape(sent.Branch)
					view.Sent = append(view.Sent, sentView{place, sent.Branch, sent.At, at})
				}
			}
			return view
		}),
	}
}

// addSaving adds what shows and changes where the notes are saved to mux.
func addSaving(mux *http.ServeMux, s NoteSaving) {
	mux.HandleFunc("GET /saving.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("content-type", "text/javascript; charset=utf-8")
		_, _ = w.Write(savingScript)
	})
	mux.HandleFunc("GET /api/saving", func(w http.ResponseWriter, _ *http.Request) {
		shown, err := s.ShowSaving.Execute()
		view := viewSaving(shown)
		if err != nil {
			view.Problem = err.Error()
		}
		web.Send(w, http.StatusOK, view)
	})
	changing := &sync.Mutex{}
	// then saves at once after a change that worked.
	then := func(refusal notes.Refusal, err error) (string, error) {
		if refusal == "" && err == nil {
			s.now()
		}
		return string(refusal), err
	}
	mux.HandleFunc("POST /api/saving/on", change(changing, func(body struct {
		Place      notes.SavingPlace
		Repository string
		Online     map[string]bool
	}) (string, error) {
		in := saving.TurnOnSavingInput{Place: body.Place, Repository: body.Repository, Online: map[string]bool{}}
		for project, online := range body.Online {
			in.Online[projectOfNotes(project)] = online
		}
		return then(s.TurnOnSaving.Execute(in))
	}))
	mux.HandleFunc("POST /api/saving/off", change(changing, func(body struct{ Place notes.SavingPlace }) (string, error) {
		return then(s.TurnOffSaving.Execute(body.Place))
	}))
	mux.HandleFunc("POST /api/saving/project", change(changing, func(body struct {
		Project string
		Online  bool
	}) (string, error) {
		return then(s.ChooseOnline.Execute(saving.ChooseOnlineInput{Project: projectOfNotes(body.Project), Online: body.Online}))
	}))
	mux.HandleFunc("POST /api/saving/file", change(changing, func(body struct {
		Project, Path, ID string
		Save              bool
	}) (string, error) {
		return then(s.SettleLeftOut.Execute(saving.SettleLeftOutInput{
			Project: projectOfNotes(body.Project), Path: inCore(body.Project, body.Path), ID: body.ID, Save: body.Save,
		}))
	}))
	mux.HandleFunc("POST /api/saving/again", change(changing, func(body struct{ Place notes.SavingPlace }) (string, error) {
		return then(s.BeginSavingAgain.Execute(body.Place))
	}))
	// The user waits for this one, to see whether it works now.
	mux.HandleFunc("POST /api/saving/now", change(changing, func(struct{}) (string, error) {
		_ = s.SaveNotes.Execute() // the page shows what it says of each place
		return "", nil
	}))
}
