package presentation

import (
	"context"
	_ "embed"
	"log"
	"net/http"
	"net/url"
	"slices"
	"sync"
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
	// SaveNotes saves what changed, until ctx ends. It runs again and again while the page is
	// served.
	SaveNotes interface {
		Execute(ctx context.Context) error
	}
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
	// watch saves again and again, or is nil while no page is served.
	watch *savingWatch
}

const (
	eachSave = 2 * time.Minute
	// afterFailure is longer, so that a server is not asked in vain all the time.
	afterFailure = 5 * time.Minute
)

// atMost is how long qbs waits for a save that it cut off. What may still go on then only asks a
// server something, and writes nothing.
const atMost = 10 * time.Second

// savingWatch saves the notes for as long as qbs runs, but not while another qbs is in its place,
// since qbs leaves the watch for that long too.
type savingWatch struct {
	soon chan struct{}
	// saving holds a token while notes are saved, and after leave.
	saving chan struct{}
	mu     sync.Mutex
	// running ends with stop, which cuts off what is being sent. The next save finds out whether
	// it arrived.
	running context.Context
	stop    context.CancelFunc
	// left says that leave has the token.
	left bool
}

func newSavingWatch() *savingWatch {
	w := &savingWatch{soon: make(chan struct{}, 1), saving: make(chan struct{}, 1)}
	w.running, w.stop = context.WithCancel(context.Background())
	return w
}

// leave returns once no notes are being saved, and none are saved after it.
func (w *savingWatch) leave() {
	w.mu.Lock()
	w.stop()
	w.mu.Unlock()
	select {
	case w.saving <- struct{}{}:
		w.left = true
	case <-time.After(atMost):
	}
}

// stays has the watch go on, after a leave that came to nothing.
func (w *savingWatch) stays() {
	w.mu.Lock()
	w.running, w.stop = context.WithCancel(context.Background())
	w.mu.Unlock()
	if w.left {
		w.left = false
		<-w.saving
	}
}

// save does so once, unless qbs is leaving.
func (w *savingWatch) save(saveNotes SaveNotes) error {
	if w == nil {
		return saveNotes.Execute(context.Background())
	}
	w.saving <- struct{}{}
	defer func() { <-w.saving }()
	w.mu.Lock()
	running := w.running
	w.mu.Unlock()
	return saveNotes.Execute(running)
}

// run saves a while after versions are kept.
func (w *savingWatch) run(saveNotes SaveNotes) {
	said := ""
	wait := 3 * firstLook // so that the Forgejo that comes with qbs can start first
	for {
		select {
		case <-time.After(wait):
		case <-w.soon:
		}
		problem := ""
		wait = eachSave
		if err := w.save(saveNotes); err != nil {
			problem, wait = err.Error(), afterFailure
		}
		if problem != "" && problem != said {
			log.Print("some notes are not saved: ", problem)
		}
		said = problem
	}
}

// now has the watch save at once.
func (w *savingWatch) now() {
	if w == nil {
		return
	}
	select {
	case w.soon <- struct{}{}:
	default: // it is about to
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
			s.watch.now()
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
	// The user waits for this one, to see whether it works now. When that takes long the page
	// follows it, since qbs answers whoever asked before it ends.
	mux.HandleFunc("POST /api/saving/now", change(changing, func(struct{}) (string, error) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = s.watch.save(s.SaveNotes) // the page shows what it says of each place
		}()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
		}
		return "", nil
	}))
}
