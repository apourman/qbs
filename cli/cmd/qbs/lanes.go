package main

import (
	"cmp"
	"context"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/apourman/qbs"
	lanespage "github.com/apourman/qbs/app/lanes/presentation"
	overviewpage "github.com/apourman/qbs/app/overview/presentation"
	lanescli "github.com/apourman/qbs/cli/lanes/presentation"
	agentfiles "github.com/apourman/qbs/core/agents/data"
	agents "github.com/apourman/qbs/core/agents/domain"
	backlogfiles "github.com/apourman/qbs/core/backlog/data"
	backlogdomain "github.com/apourman/qbs/core/backlog/domain"
	backlog "github.com/apourman/qbs/core/backlog/usecases"
	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	notefiles "github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/usecases"
	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overviewdomain "github.com/apourman/qbs/core/overview/domain"
	overview "github.com/apourman/qbs/core/overview/usecases"
	shareddata "github.com/apourman/qbs/core/shared/data"
	skillfiles "github.com/apourman/qbs/core/skills/data"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
	"github.com/apourman/qbs/core/workspace/data/templates"
)

// laneCases are what everything about workers is made of. There is one of each in a program,
// so that every page knows the same workers and chats.
type laneCases struct {
	kept  *lanefiles.Folder
	shift *lanefiles.Shift
	calls *lanefiles.Calls
	code  *lanefiles.Code
	rooms lanefiles.Rooms
	// servers are the projects that are served, and stages where.
	servers *lanefiles.Servers
	stages  lanefiles.Stages
	// agents are those that the workers can be, and talker who the chats are.
	agents lanes.Agents
	talker lanes.Talker
}

func wireLanes(sandboxes sandboxCases) laneCases {
	home, _ := os.UserHomeDir()
	share := filepath.Join(home, ".local", "share", "qbs")
	kept, signIns := &lanefiles.Folder{Dir: filepath.Join(share, "lanes")}, lanefiles.SignIns{Dir: filepath.Join(share, "sign-ins")}
	claude, codex := lanefiles.Claude{Sandboxes: sandboxes.counted, SignIns: signIns}, lanefiles.Codex{Sandboxes: sandboxes.counted, SignIns: signIns}
	shelf := notesDisk()
	findNotes := notes.NewFindNotesUseCase(shelf)
	rooms := lanefiles.Rooms{
		Sandboxes: sandboxes.counted, SignIns: signIns, Size: sandboxes.counted.Size,
		Notes: lanefiles.Notes{FindNotes: findNotes, KeepNotes: keepNotes{findNotes, shelf}, Home: home, Spare: filepath.Join(share, "lanes-spare")},
		Kit:   wireKit(home, filepath.Join(share, "kit")),
	}
	return laneCases{
		rooms: rooms, servers: &lanefiles.Servers{}, stages: lanefiles.Stages{Rooms: rooms, Disks: filepath.Join(share, "lanes-disks")},
		kept: kept, shift: &lanefiles.Shift{Most: kept.AtOnce, Workers: kept.Workers, Locks: filepath.Join(share, "lanes-held")}, calls: &lanefiles.Calls{}, code: &lanefiles.Code{Folder: kept, Server: forgejoHost(sandboxes)},
		agents: lanes.Agents{claude, codex, lanefiles.OpenCode{Sandboxes: sandboxes.counted}}, talker: claude,
	}
}

// wireKit takes the skills, agents and instructions from where agents on this computer read them,
// and those that are packaged where the user has none.
func wireKit(home, dir string) lanefiles.Kit {
	kit := lanefiles.Kit{
		Dir: dir, Shipped: qbs.BuiltinSkills(), Claude: filepath.Join(home, ".claude"), Codex: codexFolder(home), OpenCode: filepath.Join(home, ".config", "opencode"), Laying: &sync.Mutex{},
		Skills: func() ([]string, error) {
			catalog, targets, err := skillfiles.SkillDirs{}.Dirs()
			return append(targets, catalog), err
		},
		Usual: func() (map[string][]byte, error) {
			instructions, err := templates.Canonical{}.Read("instructions.md")
			if err != nil {
				return nil, err
			}
			usual := map[string][]byte{".claude/rules/qbs.md": instructions, ".codex/AGENTS.md": instructions, ".opencode/AGENTS.md": instructions}
			catalog, err := agentfiles.BuiltinCatalog{}.Load()
			if err != nil {
				return nil, err
			}
			for _, harness := range []agents.Harness{agents.Claude, agents.Codex} {
				helpers, err := agents.Generate(catalog, harness)
				if err != nil {
					return nil, err
				}
				for _, helper := range helpers {
					usual[helper.Path] = helper.Data
				}
			}
			return usual, nil
		},
		Program: lanefiles.OwnProgram{},
	}
	if runtime.GOOS != "linux" {
		kit.Program = lanefiles.PackedProgram{Releases: shareddata.GitHub{Client: http.DefaultClient}, Version: version, Processor: runtime.GOARCH}
	}
	return kit
}

// codexFolder is where Codex on this computer keeps what is its own, as qbs sync finds it.
func codexFolder(home string) string {
	return cmp.Or(os.Getenv("CODEX_HOME"), filepath.Join(home, ".codex"))
}

// keepNotes implements lanes.KeepNotes with the versions that the notes feature keeps.
type keepNotes struct {
	find  notes.FindNotesUseCase
	shelf notefiles.Disk
}

func (k keepNotes) Execute(project lanes.Project) (tooBig []string, err error) {
	versions := &notefiles.Histories{Dir: k.shelf.Versions(), Folder: filepath.Dir(project.Code), FindNotes: k.find, Disk: k.shelf}
	history, err := versions.Of(filepath.Base(project.Code))
	if err != nil {
		return nil, err
	}
	large, err := history.KeepAll()
	for _, file := range large {
		tooBig = append(tooBig, file.Path)
	}
	return tooBig, err
}

func (l laneCases) signIn(agent lanes.SignInAgent) workers.SignInToAgentUseCase {
	return workers.NewSignInToAgentUseCase(l.kept, l.rooms, agent)
}

func (l laneCases) showSignIn(agent lanes.Agent) workers.ShowSignInUseCase {
	return workers.NewShowSignInUseCase(l.kept, agent)
}

// signingIn has the user sign in to each agent from the page.
func (l laneCases) signingIn() (all []*overviewpage.SigningIn) {
	for _, agent := range l.agents {
		if agent, signs := agent.(lanes.SignInAgent); signs {
			all = append(all, overviewpage.NewSigningIn(agent.Name(), l.signIn(agent), l.showSignIn(agent), overviewpage.SignInWait))
		}
	}
	return all
}

// signInCommands has them sign in on a terminal.
func (l laneCases) signInCommands() (all []lanescli.Agent) {
	for _, agent := range l.agents {
		if agent, signs := agent.(lanes.SignInAgent); signs {
			all = append(all, lanescli.Agent{Name: agent.Name(), SignInToAgent: l.signIn(agent)})
		}
	}
	return all
}

func (l laneCases) clearLane() workers.ClearLaneUseCase {
	return workers.NewClearLaneUseCase(l.kept, l.shift, l.calls, l.rooms, l.servers, l.stages)
}

// inBackground runs what a worker does, which goes on after the click that began it.
func inBackground(run func() error) {
	go func() {
		if err := run(); err != nil {
			log.Print("a worker: ", err)
		}
	}()
}

// updateItemIn changes the items of project. Everything in qbs that does gets it here, so that
// each has the lane that says what is not done yet.
func (l laneCases) updateItemIn(project overviewdomain.Project) backlog.UpdateItemUseCase {
	return backlog.NewUpdateItemUseCase(backlogfiles.Store{Dir: itemsDir(project)}, l.askLane(project))
}

func (l laneCases) askLane(project overviewdomain.Project) workflows.AskLaneUseCase {
	return workflows.NewAskLaneUseCase(workers.NewShowItemUseCase(l.kept, l.shift), laneOf(project))
}

// laneOf is project as its lane knows it: by where its code really is, so that it has one lane
// whichever way somebody came to its folder.
func laneOf(project overviewdomain.Project) lanes.Project {
	return lanes.Project{Name: project.Name, Code: realFolder(project.Dir)}
}

func realFolder(folder string) string {
	if real, err := shareddata.RealPath(folder); err == nil {
		return real
	}
	return folder
}

// projectIn finds the projects of store.
func projectIn(store overviewfiles.Store) func(name string) (lanes.Project, error) {
	return func(name string) (lanes.Project, error) {
		project, err := store.Project(name)
		if err != nil {
			return lanes.Project{}, err
		}
		return laneOf(project), nil
	}
}

// projectsOf hands the projects that are on the list, as list finds them, to the lanes.
func projectsOf(listProjects interface {
	Execute() ([]overviewdomain.Project, error)
}) func() ([]lanes.Project, error) {
	return func() ([]lanes.Project, error) {
		found, err := listProjects.Execute()
		var listed []lanes.Project
		for _, project := range found {
			listed = append(listed, laneOf(project))
		}
		return listed, err
	}
}

// tidied has the sandboxes that an earlier qbs left looked after, and says when that is over.
// Until then no worker or chat gets one: it could be stopped under them.
type tidied struct {
	workers.TidyLanesUseCase
	over chan struct{}
	once *sync.Once
}

func (t tidied) Execute(ctx context.Context, folder string) error {
	defer t.once.Do(func() { close(t.over) })
	return t.TidyLanesUseCase.Execute(ctx, folder)
}

// items wires what needs the backlog of a project of store. later runs what goes on by itself.
func (l laneCases) items(store overviewfiles.Store, later func(run func() error)) func(project lanes.Project) (lanespage.Items, error) {
	return func(project lanes.Project) (lanespage.Items, error) {
		found, err := store.Project(project.Name)
		if err != nil {
			return lanespage.Items{}, err
		}
		var kept backlogdomain.Store = noItems{}
		if found.Folders["backlog"] != "" {
			kept = backlogfiles.Store{Dir: itemsDir(found)}
		}
		listItems, updateItem, addToItem := backlog.NewListItemsUseCase(kept), backlog.NewUpdateItemUseCase(kept, l.askLane(found)), backlog.NewAddToItemUseCase(kept)
		itsBacklog := standings{listItems}
		remindOfList := workers.NewRemindOfListUseCase(l.kept, l.shift, l.calls, itsBacklog)
		desk := lanespage.Desk{ListItems: listItems, SaveWorkersItem: backlog.NewSaveWorkersItemUseCase(kept)}
		startWorker := workers.NewStartWorkerUseCase(l.kept, l.shift, l.agents, itsBacklog)
		buildItem := workflows.NewBuildItemUseCase(workers.NewRunWorkerUseCase(l.kept, l.shift, l.calls, l.code, l.rooms, desk, l.agents), listItems, updateItem)
		passOnToWorker := workflows.NewPassOnToWorkerUseCase(workers.NewTellWorkerUseCase(l.kept, l.shift, itsBacklog), listItems, updateItem, buildItem, later)
		return lanespage.Items{
			ListItems: listItems, CreateItem: backlog.NewCreateItemUseCase(kept), AddToItem: addToItem,
			ShowList:             workers.NewShowListUseCase(l.kept, l.shift, itsBacklog),
			PutOnList:            workers.NewPutOnListUseCase(l.kept, l.shift, itsBacklog),
			LeaveItem:            workflows.NewLeaveItemUseCase(workers.NewGiveUpItemUseCase(l.kept, l.shift, itsBacklog), addToItem, updateItem),
			StopWorker:           workflows.NewStopItemWorkerUseCase(workers.NewStopWorkerUseCase(l.kept, l.shift), listItems, updateItem),
			ChangeList:           workflows.NewChangeItemsListUseCase(workers.NewChangeListUseCase(l.kept, l.shift, l.calls, itsBacklog), listItems, addToItem, updateItem),
			GiveItemToWorker:     workflows.NewGiveItemToWorkerUseCase(listItems, startWorker, updateItem, buildItem, later),
			GiveTaskToWorker:     workflows.NewGiveTaskToWorkerUseCase(startWorker, buildItem, later),
			PassOnToWorker:       passOnToWorker,
			BringInItem:          workflows.NewBringInItemUseCase(workers.NewBringInWorkUseCase(l.kept, l.shift, l.code, l.servers), addToItem, updateItem, remindOfList),
			CheckItem:            workflows.NewCheckItemUseCase(workers.NewConfirmCheckUseCase(l.kept), addToItem, updateItem, remindOfList),
			CarryOn:              workflows.NewCarryOnUseCase(workers.NewShowCutOffUseCase(l.kept, l.shift), passOnToWorker, workers.NewTryChatAgainUseCase(l.calls)),
			LeaveInterruptedWork: workflows.NewLeaveInterruptedWorkUseCase(workers.NewLeaveCutOffUseCase(l.kept, l.shift), listItems, updateItem),
		}, nil
	}
}

// standings implements lanes.Backlog with a project's items.
type standings struct{ listItems lanespage.ListItems }

func (s standings) Standings() (map[string]lanes.Standing, error) {
	list, err := s.listItems.Execute()
	if list == nil && err != nil {
		return nil, err // one that cannot be read hides no other
	}
	all := make(map[string]lanes.Standing, len(list))
	for _, item := range list {
		all[item["id"]] = lanes.Standing{Title: item.Title(), Status: item["status"], WaitsOn: item["waits-on"], Untriaged: item.Untriaged()}
	}
	return all, nil
}

// noItems is the backlog of a project that has none.
type noItems struct{}

func (noItems) List() ([]backlogdomain.Item, error)                { return nil, fs.ErrNotExist }
func (noItems) Get(string) (backlogdomain.Item, error)             { return nil, fs.ErrNotExist }
func (noItems) Add(backlogdomain.Item) (backlogdomain.Item, error) { return nil, fs.ErrNotExist }
func (noItems) Read(string) backlogdomain.Item                     { return nil }
func (noItems) Put(backlogdomain.Item) (backlogdomain.Item, error) { return nil, fs.ErrNotExist }

// page wires what the pages show of the workers and chats of the projects in store, and what
// those chats can do. A program serves one page at a time.
func (l laneCases) page(store overviewfiles.Store) lanespage.Lanes {
	booths := lanefiles.Booths{Rooms: l.rooms}
	tidy := tidied{workers.NewTidyLanesUseCase(l.kept, l.shift, l.calls, l.code, l.rooms, booths), make(chan struct{}), &sync.Once{}}
	later := func(run func() error) { inBackground(func() error { <-tidy.over; return run() }) }
	page := lanespage.Lanes{
		Folder: realFolder(store.Folder), Find: projectIn(store), List: projectsOf(overview.NewListProjectsUseCase(store)), Items: l.items(store, later),
		ShowAtOnce:      workers.NewShowAtOnceUseCase(l.kept),
		StopChat:        workers.NewStopChatUseCase(l.kept, l.calls),
		StopLanes:       workers.NewStopLanesUseCase(l.kept, l.shift, l.calls, l.servers),
		ShowServed:      workers.NewShowServedUseCase(l.kept, l.servers),
		StopServing:     workers.NewStopServingUseCase(l.kept, l.servers),
		ChooseAtOnce:    workers.NewChooseAtOnceUseCase(l.kept, l.shift),
		ShowLane:        workers.NewShowLaneUseCase(l.kept, l.shift, l.rooms),
		ShowLanes:       workers.NewShowLanesUseCase(l.kept, l.shift, l.calls),
		ShowAgents:      workers.NewShowAgentsUseCase(l.kept, l.agents),
		AllowFreeModels: workers.NewAllowFreeModelsUseCase(l.kept, l.shift, l.agents),
		ShowItem:        workers.NewShowItemUseCase(l.kept, l.shift),
		ShowWorker:      workers.NewShowWorkerUseCase(l.kept, l.shift),
		ShowChat:        workers.NewShowChatUseCase(l.kept, l.calls),
		ShowNumbers:     workers.NewShowNumbersUseCase(l.kept, l.talker),
		ChooseModel:     workers.NewChooseModelUseCase(l.kept, l.talker),
		SayToChat:       workers.NewSayToChatUseCase(l.kept, l.calls),
		TryChatAgain:    workers.NewTryChatAgainUseCase(l.calls),
		CloseChats:      workers.NewCloseChatsUseCase(l.calls),
		ShowAtWork:      workers.NewShowAtWorkUseCase(l.shift, l.calls),
		AnnounceClosing: workers.NewAnnounceClosingUseCase(l.shift),
		Tidying:         &sync.WaitGroup{},
		ShowChange:      workers.NewShowChangeUseCase(l.kept, l.code),
		CopyWork:        workers.NewCopyWorkUseCase(l.kept, l.code),
		StopWorker:      workers.NewStopWorkerUseCase(l.kept, l.shift),
		TryProjectAgain: workers.NewTryProjectAgainUseCase(l.kept),
		ClearLane:       l.clearLane(),
		TidyLanes:       tidy,
		LookForOthers:   workers.NewLookForOthersUseCase(l.shift),
	}
	runChat := workers.NewRunChatUseCase(l.kept, l.calls, booths, l.talker, lanespage.Tools{
		Items: page.Items, ShowAgents: page.ShowAgents, ShowLane: page.ShowLane, ShowWorker: page.ShowWorker, EndCommand: workers.NewEndCommandUseCase(l.kept, l.shift, l.rooms),
		OutlineProject: workers.NewOutlineProjectUseCase(l.code), TryWork: workers.NewTryWorkUseCase(l.kept, l.shift, l.code, l.rooms, l.agents[0].Name()), AskUser: workers.NewAskUserUseCase(l.kept),
		ServeProject: workers.NewServeProjectUseCase(l.kept, l.servers, l.stages, l.code, l.rooms), StopServing: page.StopServing,
	})
	l.calls.Run = func(ctx context.Context, project lanes.Project, rung <-chan struct{}) error {
		select {
		case <-tidy.over:
		case <-ctx.Done():
			return nil
		}
		return runChat.Execute(ctx, workers.RunChatInput{Project: project, Rung: rung})
	}
	return page
}

// removeProject takes a project of store off the list, with the sandboxes of its workers.
func (l laneCases) removeProject(store overviewfiles.Store) workflows.RemoveProjectUseCase {
	return workflows.NewRemoveProjectUseCase(overview.NewRemoveProjectUseCase(store), l.clearLane(), projectIn(store))
}
