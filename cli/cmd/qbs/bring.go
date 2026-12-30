package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"

	notesfiles "github.com/apourman/qbs/core/notes/data"
	notesdomain "github.com/apourman/qbs/core/notes/domain"
	notes "github.com/apourman/qbs/core/notes/usecases"
	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/usecases"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	making "github.com/apourman/qbs/core/projects/usecases"
	sharedfiles "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// bringCases bring a project in from elsewhere.
type bringCases struct {
	look    workflows.LookAtOriginalUseCase
	bringIn workflows.BringInProjectUseCase
}

// codeServers are the Forgejo and the GitHub that the user connected.
func codeServers(sandboxes sandboxCases) projectfiles.CodeServers {
	home, _ := os.UserHomeDir()
	ours := sandboxes.Forgejo
	return projectfiles.CodeServers{
		Forgejo: projectfiles.Forgejo{TokenFile: filepath.Join(home, ".config", "qbs", "forgejo-token"), Usual: usualForgejo,
			SignsIn: runtime.GOOS == "windows", WithoutSSH: ours.At, Absent: func(address string) bool {
				return ours.Absent(context.Background(), address)
			}},
		GitHub: projectfiles.GitHub{Settings: projectfiles.Settings{Home: home}},
		Moved:  runtime.GOOS == "windows",
	}
}

// bringing wires them for the projects in folder, which store lists.
func bringing(folder string, store overviewfiles.Store, sandboxes sandboxCases) bringCases {
	home, _ := os.UserHomeDir()
	disk, servers := projectfiles.Disk{Folder: folder, Settings: projectfiles.Settings{Home: home}}, codeServers(sandboxes)
	copies := projectfiles.Copies{Folder: folder}
	lookAtCode := making.NewLookAtOriginalUseCase(runtime.GOOS == "windows", disk, projectfiles.Originals{}, servers, copies)
	there := func(place shared.Place) notesdomain.There {
		return notesfiles.There{From: sharedfiles.OpenOriginal(place), WSL: place.WSL, NotesFolders: projectfiles.NotesFoldersOf}
	}
	claude := claudeSettings()
	return bringCases{
		look: workflows.NewLookAtOriginalUseCase(lookAtCode, notes.NewLookAtNotesThereUseCase(there, time.Now)),
		bringIn: workflows.NewBringInProjectUseCase(
			lookAtCode,
			making.NewBringCodeUseCase(servers, copies),
			making.NewBringFilesUseCase(copies),
			notes.NewBringNotesUseCase(there, notesfiles.Brought{Moves: noteMoves()}),
			notes.NewKeepMemoriesUseCase(notesDisk(), claude.Moves, claude),
			overview.NewRestoreProjectUseCase(store),
			making.NewFinishBringingUseCase(copies),
		),
	}
}
