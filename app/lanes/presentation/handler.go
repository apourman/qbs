// Package presentation serves what the pages show of a project's workers and its chat: on an item
// what a worker does and made, on the project's page what workers cannot do for it, and the page
// of the chat. It also has the tools by which the chat itself comes in.
package presentation

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

//go:embed lanes.js lanes.css chat.js chat.css numbers.js numbers.css workshop.js workshop.css
var files embed.FS

//go:embed chat.html
var chatPage []byte

// The use cases about a project's workers.
type (
	// ShowLane says what they do and what they cannot.
	ShowLane interface {
		Execute(ctx context.Context, project lanes.Project) (workers.ShownLane, error)
	}
	// ShowLanes shows those of many projects at once.
	ShowLanes interface {
		Execute(projects []lanes.Project) []workers.GlimpsedLane
	}
	// ShowAgents says who can be a worker.
	ShowAgents interface {
		Execute(project lanes.Project) []workers.ReadyAgent
	}
	// AllowFreeModels takes the user's word on free models in a project.
	AllowFreeModels interface {
		Execute(in workers.AllowFreeModelsInput) error
	}
	// ShowItem says how one item is coming on.
	ShowItem interface {
		Execute(in workers.ShowItemInput) (workers.ShownItem, error)
	}
	// ShowWorker shows one worker.
	ShowWorker interface {
		Execute(in workers.ShowWorkerInput) (workers.ShownItem, error)
	}
	// ShowChat shows the conversation of a project.
	ShowChat interface {
		Execute(project lanes.Project) (workers.ShownChat, error)
	}
	// ShowNumbers shows the model, the tokens and what is left of the plan.
	ShowNumbers interface {
		Execute(project lanes.Project) (workers.ShownNumbers, error)
	}
	// ChooseModel sets the model and effort of a chat.
	ChooseModel interface {
		Execute(in workers.ChooseModelInput) (refusal string, err error)
	}
	// SayToChat takes what the user says or answers.
	SayToChat interface {
		Execute(in workers.SayToChatInput) (refusal string, err error)
	}
	// TryChatAgain has a chat that could not go on try once more.
	TryChatAgain interface{ Execute(project lanes.Project) }
	// StopChat ends what a chat is at.
	StopChat interface {
		Execute(project lanes.Project) error
	}
	// StopLanes ends all that goes on in lanes.
	StopLanes interface {
		Execute(projects []lanes.Project) error
	}
	// LeaveInterruptedWork leaves what was interrupted as it is.
	LeaveInterruptedWork interface {
		Execute(project lanes.Project) error
	}
	// ShowAtOnce says how many workers work at a time.
	ShowAtOnce interface{ Execute() (int, error) }
	// ChooseAtOnce sets how many workers work at a time.
	ChooseAtOnce interface {
		Execute(n int) (refusal string, err error)
	}
	// CarryOn has interrupted work go on.
	CarryOn interface {
		Execute(in workflows.CarryOnInput) (refusal string, err error)
	}
	// CloseChats closes every chat.
	CloseChats interface{ Execute() }
	// ShowAtWork says who is at work.
	ShowAtWork interface{ Execute() lanes.WorkNow }
	// AnnounceClosing says that this qbs is about to close.
	AnnounceClosing interface{ Execute() }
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
		Execute(in workers.StopWorkerInput) (*lanes.WorkerEnded, error)
	}
	// StopItemWorker ends one worker, and sees to its item.
	StopItemWorker interface {
		Execute(in workers.StopWorkerInput) error
	}
	// TryProjectAgain forgets what workers cannot do.
	TryProjectAgain interface {
		Execute(project lanes.Project) error
	}
	// ClearLane removes the sandboxes of a project.
	ClearLane interface {
		Execute(ctx context.Context, project lanes.Project) error
	}
	// ShowServed says whether a project runs at its address.
	ShowServed interface {
		Execute(project lanes.Project) (lanes.Serving, error)
	}
	// StopServing stops what runs at a project's address.
	StopServing interface {
		Execute(in workers.StopServingInput) error
	}
	// TidyLanes looks after the sandboxes that an earlier qbs left.
	TidyLanes interface {
		Execute(ctx context.Context, folder string) error
	}
	// GiveItemToWorker gives a backlog item to a worker.
	GiveItemToWorker interface {
		Execute(in workflows.GiveItemToWorkerInput) (workflows.GivenItem, error)
	}
	// BringInItem puts what was made in the project.
	BringInItem interface {
		Execute(ctx context.Context, in workers.BringInWorkInput) (workers.BroughtInWork, error)
	}
	// ShowList shows the list of items that the chat works through.
	ShowList interface {
		Execute(project lanes.Project) (workers.ShownList, error)
	}
	// ChangeList changes that list as the user says.
	ChangeList interface {
		Execute(in workers.ChangeListInput) error
	}
	// CheckItem takes the user's word that they checked it.
	CheckItem interface {
		Execute(in workers.ConfirmCheckInput) error
	}
)

// LookForOthers reports whether another qbs serves a folder too.
type LookForOthers interface{ Execute(folder string) bool }

// elsewhere tells the user of another qbs at the folder.
const elsewhere = "Another qbs is running on this folder too. Its workers show as at work here: stop or change them in that one, or stop that one."

// Items are the use cases that need the backlog of one project, or change it too. Those about
// the backlog alone fail with an error matching fs.ErrNotExist when the project has none.
type Items struct {
	ListItems            ListItems
	CreateItem           CreateItem
	AddToItem            AddToItem
	ShowList             ShowList
	PutOnList            PutOnList
	LeaveItem            LeaveItem
	ChangeList           ChangeList
	GiveItemToWorker     GiveItemToWorker
	GiveTaskToWorker     GiveTaskToWorker
	PassOnToWorker       PassOnToWorker
	BringInItem          BringInItem
	CheckItem            CheckItem
	CarryOn              CarryOn
	LeaveInterruptedWork LeaveInterruptedWork
	StopWorker           StopItemWorker
}

// Lanes serves the workers of the projects in a folder.
type Lanes struct {
	// Folder holds the projects.
	Folder string
	// Find returns the project called name, or an error matching fs.ErrNotExist.
	Find func(name string) (lanes.Project, error)
	// List returns all of them that the user did not remove.
	List func() ([]lanes.Project, error)
	// Items returns the use cases for the backlog of project.
	Items           func(project lanes.Project) (Items, error)
	LookForOthers   LookForOthers
	ShowAtOnce      ShowAtOnce
	StopChat        StopChat
	StopLanes       StopLanes
	ChooseAtOnce    ChooseAtOnce
	ShowLane        ShowLane
	ShowLanes       ShowLanes
	ShowAgents      ShowAgents
	AllowFreeModels AllowFreeModels
	ShowItem        ShowItem
	ShowWorker      ShowWorker
	ShowChat        ShowChat
	ShowNumbers     ShowNumbers
	ChooseModel     ChooseModel
	SayToChat       SayToChat
	TryChatAgain    TryChatAgain
	CloseChats      CloseChats
	ShowAtWork      ShowAtWork
	AnnounceClosing AnnounceClosing
	// Tidying counts the looks after an earlier qbs that run, which Close waits for.
	Tidying         *sync.WaitGroup
	ShowChange      ShowChange
	CopyWork        CopyWork
	StopWorker      StopWorker
	TryProjectAgain TryProjectAgain
	ClearLane       ClearLane
	TidyLanes       TidyLanes
	ShowServed      ShowServed
	StopServing     StopServing
}

type laneView struct {
	Known   bool     `json:"known"`
	Limits  []string `json:"limits"`
	Missing string   `json:"missing"`
	// Refusal is why the project gets no workers, or "".
	Refusal   string       `json:"refusal"`
	Workers   []workerView `json:"workers"`
	Sandboxes int          `json:"sandboxes"`
	// FreeModels says that the user allowed them here.
	FreeModels bool `json:"freeModels"`
	// Unsaved says that clearing them loses work.
	Unsaved bool `json:"unsaved"`
}

// glimpseView is a lane beside the others, as the page reads all of them again and again.
type glimpseView struct {
	Project string `json:"project"`
	Missing string `json:"missing"`
	// Busy says that the chat is at work.
	Busy    bool   `json:"busy"`
	Trouble string `json:"trouble"`
	// CutOff is there when work in the lane was interrupted and can go on.
	CutOff *cutOffView `json:"cutOff"`
	// Question waits for the user, or is null, and Last is what they or the chat said last, or null.
	Question *entryView   `json:"question"`
	Last     *entryView   `json:"last"`
	Workers  []workerView `json:"workers"`
	Problem  string       `json:"problem"`
	// List is what the chat works through, or null.
	List *listView `json:"list"`
	// Served is what runs at the project's address, or null.
	Served *servedView `json:"served"`
}

// servedView is what runs at a project's address, or why it does not.
type servedView struct {
	State   lanes.ServingState `json:"state"`
	Address string             `json:"address"`
	Note    string             `json:"note"`
	Why     string             `json:"why"`
}

// served is nil when nothing is to be said of serving project.
func (l Lanes) served(project lanes.Project) (*servedView, error) {
	serving, err := l.ShowServed.Execute(project)
	if err != nil || serving.State == "" {
		return nil, err
	}
	return &servedView{serving.State, serving.Address, serving.Note, serving.Why}, nil
}

type listView struct {
	Stopped bool `json:"stopped"`
	// Over says that nothing of it is left to do, and Idle that something is and nobody is at it.
	Over bool `json:"over"`
	Idle bool `json:"idle"`
	// Refusal is why the project gets no workers, or "", and Problem why the list cannot be shown.
	Refusal string      `json:"refusal"`
	Problem string      `json:"problem"`
	Places  []placeView `json:"places"`
}

type placeView struct {
	Item  string           `json:"item"`
	Title string           `json:"title"`
	State lanes.PlaceState `json:"state"`
	// Begun says that its turn has come, Over that the list is done with it, and Behind is what it waits for.
	Begun  bool   `json:"begun"`
	Over   bool   `json:"over"`
	Behind string `json:"behind"`
	Left   string `json:"left"`
	// Outside says that what a worker made for it is not in the project.
	Outside bool `json:"outside"`
}

// list is that of project, which is read where there is one. waits says that the chat is at work, or
// cannot go on before the user did something else.
func (l Lanes) list(project lanes.Project, there, waits bool) *listView {
	if !there {
		return nil
	}
	var shown workers.ShownList
	items, err := l.Items(project)
	if err == nil {
		shown, err = items.ShowList.Execute(project)
	}
	if err != nil {
		return &listView{Places: []placeView{}, Problem: "qbs cannot read the backlog, so the list stands still: " + err.Error()}
	}
	return &listView{shown.Stopped, lanes.AllOver(shown.Places), shown.Idle && !waits, shown.Refusal, "", views(shown.Places, func(p lanes.Place) placeView {
		return placeView{p.Item, p.Title, p.State, p.Begun(), p.Over(), p.Behind, p.Left, p.Outside()}
	})}
}

// cutOffView says why work was interrupted. Until is when the plan has room again, or null.
type cutOffView struct {
	Text  string     `json:"text"`
	Until *time.Time `json:"until"`
}

func viewCutOff(trouble lanes.Trouble) *cutOffView {
	if trouble.Help != lanes.CarryOn {
		return nil
	}
	view := cutOffView{Text: trouble.Text}
	if !trouble.Until.IsZero() {
		view.Until = &trouble.Until
	}
	return &view
}

// itemView is what an item shows. Worker is null when there was none.
type itemView struct {
	Closing bool        `json:"closing"`
	Limits  []string    `json:"limits"`
	Refusal string      `json:"refusal"`
	Worker  *workerView `json:"worker"`
	// Agents are those that the item can be given to, the usual one first.
	Agents []agentView `json:"agents"`
}

type agentView struct {
	Name   string      `json:"name"`
	Models []modelView `json:"models"`
}

type modelView struct {
	Name string `json:"name"`
	For  string `json:"for"`
}

type workerView struct {
	ID    string      `json:"id"`
	Item  string      `json:"item"`
	Title string      `json:"title"`
	Agent string      `json:"agent"`
	Model string      `json:"model"`
	State lanes.State `json:"state"`
	// Waiting says that it is not its turn yet.
	Waiting bool        `json:"waiting"`
	Trouble string      `json:"trouble"`
	Help    lanes.Help  `json:"help"`
	CutOff  *cutOffView `json:"cutOff"`
	// CanCarryOn says that the user can have it go on.
	CanCarryOn bool      `json:"canCarryOn"`
	Started    time.Time `json:"started"`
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
	// Large says how the large files show that came with it, or is "".
	Large string `json:"large"`
	Copy  string `json:"copy"`
	// Uses is the model that its agent said it runs on, or "", and Tokens what it used.
	Uses   string       `json:"uses"`
	Tokens []tokensView `json:"tokens"`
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
	// Starts says that it is a file by which programs start by themselves.
	Starts bool `json:"starts"`
}

type reportView struct {
	Summary string   `json:"summary"`
	Checked []string `json:"checked"`
	Left    []string `json:"left"`
	Look    []string `json:"look"`
	// Question is what a worker that waits wants to know.
	Question string `json:"question"`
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
	view := workerView{
		ID: w.ID, Item: w.Item, Title: w.Title, Agent: w.Agent, Model: w.Model, State: w.State, Waiting: w.Waiting, Trouble: w.Trouble.Text, Help: w.Trouble.Help,
		CanCarryOn: w.CanCarryOn(),
		Started:    w.Started, Seconds: int(max(until.Sub(w.Started), 0).Seconds()),
		Steps:  views(w.Steps, func(s lanes.Step) stepView { return stepView{s.Said, s.Text} }),
		Branch: w.From.Branch, Behind: w.From.Behind, Made: w.Made != "",
		Changes: views(w.Changes, func(c lanes.Change) changeView {
			return changeView{c.Path, c.Kind, c.Added, c.Removed, c.RunsInCheck(), c.StartsPrograms()}
		}),
		Report: reportView{w.Report.Summary, texts(w.Report.Checked), texts(w.Report.Left), texts(w.Report.Look), w.Report.Question},
		Waits:  w.WaitsForCheck(), Checked: w.Checked, Brought: w.Brought.Branch, Large: w.Brought.LargeNote(), Copy: w.Copy,
		Uses: w.Running.Model, Tokens: viewSpent(w.Tokens),
	}
	if w.CutOff() {
		view.CutOff = viewCutOff(w.Trouble)
	}
	return view
}

// viewListed is a worker in a list, which shows neither all steps nor the changes.
func viewListed(w lanes.Worker) workerView {
	view := viewWorker(w)
	view.Steps, view.Changes = view.Steps[max(0, len(view.Steps)-1):], []changeView{}
	return view
}

func viewEntry(e lanes.Entry) entryView {
	return entryView{e.N, e.Kind, e.Text, texts(e.List), e.Worker}
}

// longestLast is how much a lane shows of what was said last.
const longestLast = 300

func viewGlimpse(lane workers.GlimpsedLane) glimpseView {
	view := glimpseView{
		Project: lane.Project.Name, Missing: lane.Lane.Missing, Busy: lane.Now.Busy, Trouble: lane.Chat.Trouble.Text,
		Workers: views(lane.Workers, viewListed),
	}
	if lane.Problem != nil {
		view.Problem = lane.Problem.Error()
	}
	// The chat's own reason comes first, and with several the latest time.
	view.CutOff = viewCutOff(lane.Chat.Trouble)
	for _, w := range view.Workers {
		if w.CutOff != nil && (view.CutOff == nil || w.CutOff.Until != nil && (view.CutOff.Until == nil || w.CutOff.Until.After(*view.CutOff.Until))) {
			view.CutOff = w.CutOff
		}
	}
	entry := func(e lanes.Entry) *entryView {
		if e.N == 0 {
			return nil
		}
		shown := viewEntry(e)
		return &shown
	}
	view.Question, lane.Chat.Last.Text = entry(lane.Chat.Question), lanes.Cut(lane.Chat.Last.Text, longestLast)
	view.Last = entry(lane.Chat.Last)
	return view
}

// chosen is what the page sends about one worker or item. Model is who is to build the item, or "" for
// the usual one, and Allow whether free models may work on the project.
type chosen struct {
	Worker, Item, Model string
	Allow               bool
}

// chatView is a chat as its page reads it, again and again.
type chatView struct {
	Busy    bool        `json:"busy"`
	Typing  string      `json:"typing"`
	Trouble string      `json:"trouble"`
	Help    lanes.Help  `json:"help"`
	CutOff  *cutOffView `json:"cutOff"`
	// Question is the number of the entry that waits for an answer, or 0.
	Question int         `json:"question"`
	Entries  []entryView `json:"entries"`
	// Waits names the workers whose work waits for the user's check.
	Waits []string `json:"waits"`
	// List is what the chat works through, or null.
	List *listView `json:"list"`
}

type entryView struct {
	N      int             `json:"n"`
	Kind   lanes.EntryKind `json:"kind"`
	Text   string          `json:"text"`
	List   []string        `json:"list"`
	Worker string          `json:"worker"`
}

// Open looks after what an earlier qbs left, while the page is served already.
func (l Lanes) Open() {
	l.Tidying.Go(func() {
		if err := l.TidyLanes.Execute(context.Background(), l.Folder); err != nil {
			log.Print("sandboxes of an earlier qbs: ", err)
		}
	})
}

// AtWork says who is at work, or "" when nobody is.
func (l Lanes) AtWork() string { return l.ShowAtWork.Execute().Words() }

// Close closes every chat and ends every worker, and saves what they made. All of it can go on when
// qbs is there again.
func (l Lanes) Close() {
	l.AnnounceClosing.Execute()
	l.Tidying.Wait()                                                    // or the next qbs would save what an earlier one left while this one does
	l.CloseChats.Execute()                                              // first, so that none starts another worker
	_, _ = l.StopWorker.Execute(workers.StopWorkerInput{Closing: true}) // which has no error
	l.CloseChats.Execute()                                              // which a worker that just ended may have woken
	_ = l.StopServing.Execute(workers.StopServingInput{Closing: true})  // which has no error
}

// lane shows the workers of project.
func (l Lanes) lane(ctx context.Context, project lanes.Project) (laneView, error) {
	shown, err := l.ShowLane.Execute(ctx, project)
	return laneView{shown.Lane.Known, texts(shown.Lane.Limits), shown.Lane.Missing, shown.Lane.Refusal(), views(shown.Workers, viewListed), shown.Sandboxes, shown.FreeModels, shown.Unsaved}, err
}

// Handler serves /lanes.js, /lanes.css and what they ask for below /api/lanes/, the page of a
// project's chat at /chat/<project> with /chat.js and /chat.css, whether another qbs has the
// folder at /api/elsewhere, the parts that show the numbers
// with /numbers.js and /numbers.css, and all lanes at /api/lanes for /workshop.js and
// /workshop.css.
func (l Lanes) Handler() http.Handler {
	mux := http.NewServeMux()
	served := http.FileServerFS(files)
	for _, name := range []string{"lanes.js", "lanes.css", "chat.js", "chat.css", "numbers.js", "numbers.css", "workshop.js", "workshop.css"} {
		mux.Handle("GET /"+name, served)
	}
	mux.HandleFunc("GET /api/elsewhere", func(w http.ResponseWriter, _ *http.Request) {
		why := ""
		if l.LookForOthers.Execute(l.Folder) {
			why = elsewhere
		}
		web.Send(w, http.StatusOK, map[string]string{"why": why})
	})
	mux.HandleFunc("GET /api/lanes", func(w http.ResponseWriter, _ *http.Request) {
		projects, err := l.List()
		if err != nil {
			fail(w, err)
			return
		}
		atOnce, err := l.ShowAtOnce.Execute()
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, map[string]any{"atOnce": atOnce, "lanes": views(l.ShowLanes.Execute(projects), func(lane workers.GlimpsedLane) glimpseView {
			view := viewGlimpse(lane)
			view.List = l.list(lane.Project, lane.Chat.Lists, view.Busy || view.Question != nil || view.CutOff != nil || view.Trouble != "")
			served, err := l.served(lane.Project)
			if view.Served = served; err != nil {
				view.Problem = err.Error()
			}
			return view
		})})
	})
	mux.HandleFunc("POST /api/lanes/at-once", func(w http.ResponseWriter, r *http.Request) {
		var chosen struct{ Workers int }
		if err := json.NewDecoder(r.Body).Decode(&chosen); err != nil {
			web.Fail(w, http.StatusBadRequest, "this is not a number of workers")
			return
		}
		refusal, err := l.ChooseAtOnce.Execute(chosen.Workers)
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, map[string]string{"refusal": refusal})
	})
	mux.HandleFunc("POST /api/lanes/stop", func(w http.ResponseWriter, _ *http.Request) {
		projects, err := l.List()
		if err == nil {
			err = l.StopLanes.Execute(projects)
		}
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, map[string]string{"refusal": ""})
	})
	mux.HandleFunc("GET /chat/{project}", func(w http.ResponseWriter, r *http.Request) {
		if _, err := l.Find(r.PathValue("project")); err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("content-type", "text/html; charset=utf-8")
		_, _ = w.Write(chatPage)
	})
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
		return l.lane(r.Context(), project)
	})
	one := func(shown workers.ShownItem) itemView {
		view := itemView{Closing: shown.Closing, Limits: texts(shown.Lane.Limits), Refusal: shown.Lane.Refusal(), Agents: []agentView{}}
		if shown.Worker.ID != "" {
			worker := viewWorker(shown.Worker)
			view.Worker = &worker
		}
		return view
	}
	show("/workers/{worker}", func(r *http.Request, project lanes.Project) (any, error) {
		shown, err := l.ShowWorker.Execute(workers.ShowWorkerInput{Project: project, ID: r.PathValue("worker")})
		return one(shown), err
	})
	// after is the number of the last entry that the page has.
	show("/chat", func(r *http.Request, project lanes.Project) (any, error) {
		shown, err := l.ShowChat.Execute(project)
		if err != nil {
			return nil, err
		}
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		entries := shown.Chat.Entries
		if n := len(entries); n > 0 {
			entries = entries[min(max(after-entries[0].N+1, 0), n):]
		}
		return chatView{
			Busy: shown.Now.Busy, Typing: shown.Now.Typing, Trouble: shown.Chat.Trouble.Text, Help: shown.Chat.Trouble.Help, CutOff: viewCutOff(shown.Chat.Trouble), Question: shown.Chat.Question,
			Entries: views(entries, viewEntry), Waits: texts(shown.Waits), List: l.list(project, len(shown.Chat.List.Items) > 0, shown.Now.Busy || shown.Chat.Question != 0 || shown.Chat.Trouble.Text != ""),
		}, nil
	})
	show("/served", func(_ *http.Request, project lanes.Project) (any, error) {
		served, err := l.served(project)
		return map[string]*servedView{"served": served}, err
	})
	show("/numbers", func(_ *http.Request, project lanes.Project) (any, error) {
		shown, err := l.ShowNumbers.Execute(project)
		return viewNumbers(shown), err
	})
	show("/items/{item}", func(r *http.Request, project lanes.Project) (any, error) {
		shown, err := l.ShowItem.Execute(workers.ShowItemInput{Project: project, Item: r.PathValue("item")})
		view := one(shown)
		view.Agents = views(l.ShowAgents.Execute(project), func(a workers.ReadyAgent) agentView {
			return agentView{a.Name, views(a.Models, func(m lanes.Model) modelView { return modelView{m.Name, m.For} })}
		})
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
		given, err := items.GiveItemToWorker.Execute(workflows.GiveItemToWorkerInput{Project: project, Item: what.Item, Model: what.Model})
		return refused(given.Refusal), err
	})
	do("bring-in", func(ctx context.Context, project lanes.Project, what chosen) (any, error) {
		items, err := l.Items(project)
		if err != nil {
			return nil, err
		}
		brought, err := items.BringInItem.Execute(ctx, workers.BringInWorkInput{Project: project, ID: what.Worker})
		merged := brought.Merged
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
	do("free-models", func(_ context.Context, project lanes.Project, what chosen) (any, error) {
		return refused(""), l.AllowFreeModels.Execute(workers.AllowFreeModelsInput{Project: project, Allow: what.Allow})
	})
	do("try-again", func(_ context.Context, project lanes.Project, _ chosen) (any, error) {
		return refused(""), l.TryProjectAgain.Execute(project)
	})
	do("clear", func(ctx context.Context, project lanes.Project, _ chosen) (any, error) {
		return refused(""), l.ClearLane.Execute(ctx, project)
	})
	do("carry-on", func(_ context.Context, project lanes.Project, what chosen) (any, error) {
		items, err := l.Items(project)
		if err != nil {
			return nil, err
		}
		refusal, err := items.CarryOn.Execute(workflows.CarryOnInput{Project: project, Worker: what.Worker})
		return refused(refusal), err
	})
	do("leave", func(_ context.Context, project lanes.Project, _ chosen) (any, error) {
		items, err := l.Items(project)
		if err != nil {
			return nil, err
		}
		return refused(""), items.LeaveInterruptedWork.Execute(project)
	})
	for _, change := range []workers.ListChange{workers.StopList, workers.GoOnList, workers.ClearList, workers.MoveUp, workers.TakeOut, workers.PutBack} {
		do("list/"+string(change), func(_ context.Context, project lanes.Project, what chosen) (any, error) {
			items, err := l.Items(project)
			if err != nil {
				return nil, err
			}
			return refused(""), items.ChangeList.Execute(workers.ChangeListInput{Project: project, Change: change, Item: what.Item})
		})
	}
	do("chat/try-again", func(_ context.Context, project lanes.Project, _ chosen) (any, error) {
		l.TryChatAgain.Execute(project)
		return refused(""), nil
	})
	// Neither what the user says, their choice of model nor stopping waits for the others.
	mux.HandleFunc("POST /api/lanes/{project}/model", func(w http.ResponseWriter, r *http.Request) {
		var chosen struct{ Model, Effort string }
		project, err := l.Find(r.PathValue("project"))
		if err != nil {
			fail(w, err)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&chosen); err != nil {
			web.Fail(w, http.StatusBadRequest, "this is not a choice")
			return
		}
		refusal, err := l.ChooseModel.Execute(workers.ChooseModelInput{Project: project, Choice: lanes.Choice{Model: chosen.Model, Effort: chosen.Effort}})
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, refused(refusal))
	})
	mux.HandleFunc("POST /api/lanes/{project}/chat", func(w http.ResponseWriter, r *http.Request) {
		var said struct {
			Text     string
			Question int
		}
		project, err := l.Find(r.PathValue("project"))
		if err != nil {
			fail(w, err)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&said); err != nil {
			web.Fail(w, http.StatusBadRequest, "this is not a message")
			return
		}
		refusal, err := l.SayToChat.Execute(workers.SayToChatInput{Project: project, Text: said.Text, Question: said.Question})
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, refused(refusal))
	})
	mux.HandleFunc("POST /api/lanes/{project}/chat/stop", func(w http.ResponseWriter, r *http.Request) {
		project, err := l.Find(r.PathValue("project"))
		if err == nil {
			err = l.StopChat.Execute(project)
		}
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, refused(""))
	})
	mux.HandleFunc("POST /api/lanes/{project}/served/stop", func(w http.ResponseWriter, r *http.Request) {
		project, err := l.Find(r.PathValue("project"))
		if err == nil {
			err = l.StopServing.Execute(workers.StopServingInput{Project: project})
		}
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, refused(""))
	})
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
		items, err := l.Items(project)
		if err == nil {
			err = items.StopWorker.Execute(workers.StopWorkerInput{Project: project, ID: what.Worker})
		}
		if err != nil {
			fail(w, err)
			return
		}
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
