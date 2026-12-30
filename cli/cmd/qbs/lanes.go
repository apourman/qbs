package main

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"

	lanespage "github.com/apourman/qbs/app/lanes/presentation"
	backlogfiles "github.com/apourman/qbs/core/backlog/data"
	backlog "github.com/apourman/qbs/core/backlog/usecases"
	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// laneCases are what everything about workers is made of. There is one of each in a program,
// so that every page knows the same workers.
type laneCases struct {
	kept  *lanefiles.Folder
	shift *lanefiles.Shift
	code  *lanefiles.Code
	rooms lanefiles.Rooms
	// agent is who the workers are.
	agent lanes.Agent
}

func wireLanes(sandboxes sandboxCases) laneCases {
	home, _ := os.UserHomeDir()
	share := filepath.Join(home, ".local", "share", "qbs")
	kept, signIns := &lanefiles.Folder{Dir: filepath.Join(share, "lanes")}, lanefiles.SignIns{Dir: filepath.Join(share, "sign-ins")}
	return laneCases{
		kept: kept, shift: &lanefiles.Shift{}, code: &lanefiles.Code{Folder: kept},
		rooms: lanefiles.Rooms{Sandboxes: sandboxes.counted, SignIns: signIns, Size: sandboxes.counted.Size},
		agent: lanefiles.Claude{Sandboxes: sandboxes.counted, SignIns: signIns},
	}
}

func (l laneCases) signIn() workers.SignInToAgentUseCase {
	return workers.NewSignInToAgentUseCase(l.rooms, l.agent)
}

func (l laneCases) clearLane() workers.ClearLaneUseCase {
	return workers.NewClearLaneUseCase(l.kept, l.shift, l.rooms)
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

// page wires what the pages show of the workers of the projects in store.
func (l laneCases) page(store overviewfiles.Store) lanespage.Lanes {
	return lanespage.Lanes{
		Folder: store.Folder,
		Find:   projectIn(store),
		Items: func(project lanes.Project) (lanespage.Items, error) {
			found, err := store.Project(project.Name)
			if err == nil && found.Folders["backlog"] == "" {
				err = fs.ErrNotExist
			}
			if err != nil {
				return lanespage.Items{}, err
			}
			listItems, updateItem := listItemsIn(itemsDir(found)), backlog.NewUpdateItemUseCase(backlogfiles.Store{Dir: itemsDir(found)})
			return lanespage.Items{
				GiveItemToWorker: workflows.NewGiveItemToWorkerUseCase(listItems, workers.NewStartWorkerUseCase(l.kept, l.shift, l.agent), updateItem,
					workflows.NewBuildItemUseCase(workers.NewRunWorkerUseCase(l.kept, l.shift, l.code, l.rooms, l.agent), listItems, updateItem), inBackground),
				BringInItem: workflows.NewBringInItemUseCase(workers.NewBringInWorkUseCase(l.kept, l.code), updateItem),
				CheckItem:   workflows.NewCheckItemUseCase(workers.NewConfirmCheckUseCase(l.kept), updateItem),
			}, nil
		},
		ShowLane:        workers.NewShowLaneUseCase(l.kept, l.shift, l.rooms),
		ShowItem:        workers.NewShowItemUseCase(l.kept, l.shift),
		ShowChange:      workers.NewShowChangeUseCase(l.kept, l.code),
		CopyWork:        workers.NewCopyWorkUseCase(l.kept, l.code),
		StopWorker:      workers.NewStopWorkerUseCase(l.shift),
		TryProjectAgain: workers.NewTryProjectAgainUseCase(l.kept),
		ClearLane:       l.clearLane(),
		TidyLanes:       workers.NewTidyLanesUseCase(l.kept, l.shift, l.rooms),
	}
}

// removeProject takes a project of store off the list, with the sandboxes of its workers.
func (l laneCases) removeProject(store overviewfiles.Store) workflows.RemoveProjectUseCase {
	return workflows.NewRemoveProjectUseCase(overview.NewRemoveProjectUseCase(store), l.clearLane(), projectIn(store))
}
