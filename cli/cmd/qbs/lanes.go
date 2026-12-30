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
	overviewdomain "github.com/apourman/qbs/core/overview/domain"
	overview "github.com/apourman/qbs/core/overview/usecases"
	shareddata "github.com/apourman/qbs/core/shared/data"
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

// updateItemIn changes the items of project. Everything in qbs that does gets it here, so that
// each has the lane that says what is not done yet.
func (l laneCases) updateItemIn(project overviewdomain.Project) backlog.UpdateItemUseCase {
	return backlog.NewUpdateItemUseCase(backlogfiles.Store{Dir: itemsDir(project)}, workflows.NewAskLaneUseCase(workers.NewShowItemUseCase(l.kept, l.shift), laneOf(project)))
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

// page wires what the pages show of the workers of the projects in store.
func (l laneCases) page(store overviewfiles.Store) lanespage.Lanes {
	return lanespage.Lanes{
		Folder: realFolder(store.Folder),
		Find:   projectIn(store),
		Items: func(project lanes.Project) (lanespage.Items, error) {
			found, err := store.Project(project.Name)
			if err == nil && found.Folders["backlog"] == "" {
				err = fs.ErrNotExist
			}
			if err != nil {
				return lanespage.Items{}, err
			}
			listItems, updateItem := listItemsIn(itemsDir(found)), l.updateItemIn(found)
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
