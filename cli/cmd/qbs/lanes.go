package main

import (
	"context"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	lanespage "github.com/apourman/qbs/app/lanes/presentation"
	backlogfiles "github.com/apourman/qbs/core/backlog/data"
	backlogdomain "github.com/apourman/qbs/core/backlog/domain"
	backlog "github.com/apourman/qbs/core/backlog/usecases"
	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// laneCases are what everything about workers is made of. There is one of each in a program,
// so that every page knows the same workers and chats.
type laneCases struct {
	kept  *lanefiles.Folder
	shift *lanefiles.Shift
	calls *lanefiles.Calls
	code  *lanefiles.Code
	rooms lanefiles.Rooms
	// agent is who the workers are, and talker who the chats are.
	agent  lanes.Agent
	talker lanes.Talker
}

func wireLanes(sandboxes sandboxCases) laneCases {
	home, _ := os.UserHomeDir()
	share := filepath.Join(home, ".local", "share", "qbs")
	kept, signIns := &lanefiles.Folder{Dir: filepath.Join(share, "lanes")}, lanefiles.SignIns{Dir: filepath.Join(share, "sign-ins")}
	claude := lanefiles.Claude{Sandboxes: sandboxes.counted, SignIns: signIns}
	return laneCases{
		kept: kept, shift: &lanefiles.Shift{}, calls: &lanefiles.Calls{}, code: &lanefiles.Code{Folder: kept},
		rooms: lanefiles.Rooms{Sandboxes: sandboxes.counted, SignIns: signIns, Size: sandboxes.counted.Size},
		agent: claude, talker: claude,
	}
}

func (l laneCases) signIn() workers.SignInToAgentUseCase {
	return workers.NewSignInToAgentUseCase(l.rooms, l.agent)
}

func (l laneCases) clearLane() workers.ClearLaneUseCase {
	return workers.NewClearLaneUseCase(l.kept, l.shift, l.calls, l.rooms)
}

// inBackground runs what a worker does, which goes on after the click that began it.
func inBackground(run func() error) {
	go func() {
		if err := run(); err != nil {
			log.Print("a worker: ", err)
		}
	}()
}

// projectIn finds the projects of store.
func projectIn(store overviewfiles.Store) func(name string) (lanes.Project, error) {
	return func(name string) (lanes.Project, error) {
		project, err := store.Project(name)
		return lanes.Project{Name: project.Name, Code: project.Dir}, err
	}
}

// items wires what needs the backlog of a project of store.
func (l laneCases) items(store overviewfiles.Store) func(project lanes.Project) (lanespage.Items, error) {
	return func(project lanes.Project) (lanespage.Items, error) {
		found, err := store.Project(project.Name)
		if err != nil {
			return lanespage.Items{}, err
		}
		var kept backlogdomain.Store = noItems{}
		if found.Folders["backlog"] != "" {
			kept = backlogfiles.Store{Dir: itemsDir(found)}
		}
		listItems, updateItem := backlog.NewListItemsUseCase(kept), backlog.NewUpdateItemUseCase(kept)
		startWorker := workers.NewStartWorkerUseCase(l.kept, l.shift, l.agent)
		buildItem := workflows.NewBuildItemUseCase(workers.NewRunWorkerUseCase(l.kept, l.shift, l.calls, l.code, l.rooms, l.agent), listItems, updateItem)
		return lanespage.Items{
			ListItems: listItems, CreateItem: backlog.NewCreateItemUseCase(kept), AddToItem: backlog.NewAddToItemUseCase(kept),
			GiveItemToWorker: workflows.NewGiveItemToWorkerUseCase(listItems, startWorker, updateItem, buildItem, inBackground),
			GiveTaskToWorker: workflows.NewGiveTaskToWorkerUseCase(startWorker, buildItem, inBackground),
			PassOnToWorker:   workflows.NewPassOnToWorkerUseCase(workers.NewTellWorkerUseCase(l.kept, l.shift), listItems, updateItem, buildItem, inBackground),
			BringInItem:      workflows.NewBringInItemUseCase(workers.NewBringInWorkUseCase(l.kept, l.shift, l.code), updateItem),
			CheckItem:        workflows.NewCheckItemUseCase(workers.NewConfirmCheckUseCase(l.kept), updateItem),
		}, nil
	}
}

// noItems is the backlog of a project that has none.
type noItems struct{}

func (noItems) List() ([]backlogdomain.Item, error)                { return nil, fs.ErrNotExist }
func (noItems) Get(string) (backlogdomain.Item, error)             { return nil, fs.ErrNotExist }
func (noItems) Add(backlogdomain.Item) (backlogdomain.Item, error) { return nil, fs.ErrNotExist }
func (noItems) Put(backlogdomain.Item) (backlogdomain.Item, error) { return nil, fs.ErrNotExist }

// page wires what the pages show of the workers and chats of the projects in store, and what
// those chats can do. A program serves one page at a time.
func (l laneCases) page(store overviewfiles.Store) lanespage.Lanes {
	booths := lanefiles.Booths{Rooms: l.rooms}
	page := lanespage.Lanes{
		Folder: store.Folder, Find: projectIn(store), Items: l.items(store),
		ShowLane:        workers.NewShowLaneUseCase(l.kept, l.shift, l.rooms),
		ShowItem:        workers.NewShowItemUseCase(l.kept, l.shift),
		ShowWorker:      workers.NewShowWorkerUseCase(l.kept, l.shift),
		ShowChat:        workers.NewShowChatUseCase(l.kept, l.calls),
		SayToChat:       workers.NewSayToChatUseCase(l.kept, l.calls),
		TryChatAgain:    workers.NewTryChatAgainUseCase(l.calls),
		CloseChats:      workers.NewCloseChatsUseCase(l.calls),
		ShowChange:      workers.NewShowChangeUseCase(l.kept, l.code),
		CopyWork:        workers.NewCopyWorkUseCase(l.kept, l.code),
		StopWorker:      workers.NewStopWorkerUseCase(l.shift),
		TryProjectAgain: workers.NewTryProjectAgainUseCase(l.kept),
		ClearLane:       l.clearLane(),
		TidyLanes:       workers.NewTidyLanesUseCase(l.kept, l.shift, l.calls, l.rooms, booths),
	}
	runChat := workers.NewRunChatUseCase(l.kept, l.calls, booths, l.talker, lanespage.Tools{
		Items: page.Items, Models: l.agent.Models(), ShowLane: page.ShowLane, ShowWorker: page.ShowWorker, StopWorker: page.StopWorker,
		OutlineProject: workers.NewOutlineProjectUseCase(l.code), TryWork: workers.NewTryWorkUseCase(l.kept, l.shift, l.code, l.rooms), AskUser: workers.NewAskUserUseCase(l.kept),
	})
	l.calls.Run = func(ctx context.Context, project lanes.Project, rung <-chan struct{}) error {
		return runChat.Execute(ctx, workers.RunChatInput{Project: project, Rung: rung})
	}
	return page
}

// removeProject takes a project of store off the list, with the sandboxes of its workers.
func (l laneCases) removeProject(store overviewfiles.Store) workflows.RemoveProjectUseCase {
	return workflows.NewRemoveProjectUseCase(overview.NewRemoveProjectUseCase(store), l.clearLane(), projectIn(store))
}
