package main

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/apourman/qbs"
	backlogpage "github.com/apourman/qbs/app/backlog/presentation"
	overviewpage "github.com/apourman/qbs/app/overview/presentation"
	web "github.com/apourman/qbs/app/shared/presentation"
	overviewcli "github.com/apourman/qbs/cli/overview/presentation"
	backlogfiles "github.com/apourman/qbs/core/backlog/data"
	backlog "github.com/apourman/qbs/core/backlog/usecases"
	forgejocases "github.com/apourman/qbs/core/forgejo/usecases"
	notefiles "github.com/apourman/qbs/core/notes/data"
	notesdomain "github.com/apourman/qbs/core/notes/domain"
	notes "github.com/apourman/qbs/core/notes/usecases"
	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overviewdomain "github.com/apourman/qbs/core/overview/domain"
	overview "github.com/apourman/qbs/core/overview/usecases"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	making "github.com/apourman/qbs/core/projects/usecases"
	executablefiles "github.com/apourman/qbs/core/selfupdate/data"
	selfupdate "github.com/apourman/qbs/core/selfupdate/usecases"
	releasefiles "github.com/apourman/qbs/core/shared/data"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// beforeLookingAgain is how long a new project waits before it looks again for its
// code on GitHub. The tests in this package do not wait.
var beforeLookingAgain = 3 * time.Second

// usualForgejo is the address Forgejo gives itself unless it is told otherwise. Tests
// have none of their own there.
var usualForgejo = "http://localhost:3000"

// overviewCommands wires qbs app, which serves its page at address.
func overviewCommands(initWorkspace workflows.InitWorkspace, findBacklog overviewcli.FindBacklog, findNotes overviewdomain.FindNotes, address string, synced []overviewpage.ComparePart, executable executablefiles.Executable, sandboxes sandboxCases, lanes laneCases) overviewcli.Commands {
	desktop := overviewfiles.Desktop{Icon: web.Icon, Notices: qbs.Notices, Licence: qbs.Licence}
	_, usual, _ := net.SplitHostPort(address)
	home, _ := os.UserHomeDir()
	instances, records := overviewfiles.Instances{Key: appKey}, appRecords()
	checks := executablefiles.Checks{Path: filepath.Join(home, ".config", "qbs", "update-check.json")}
	showCheck := selfupdate.NewShowCheckUseCase(checks, executable, version)
	successor := overviewfiles.NewSuccessor()
	commands := overviewcli.Commands{
		Input:               os.Stdin,
		CheckWindowsBrowser: overview.NewCheckWindowsBrowserUseCase(overviewfiles.Networking{}),
		ShowMessage:         overview.NewShowMessageUseCase(desktop),
		FindBacklog:         findBacklog,
		ServePage: overviewpage.App{
			Open: func(folder string) overviewpage.Page {
				return overviewPage(initWorkspace, findBacklog, findNotes, folder, sandboxes, lanes)
			},
			ShowVersion: overview.NewShowVersionUseCase(overviewfiles.Program{}, version),
			ShowWindow:  overview.NewShowWindowUseCase(&overviewfiles.InstalledWindow{}, version),
			WindowWait:  5 * time.Second,
			Synced:      synced,
			ShowCheck:   showCheck,
			// Somebody waits for it on the page.
			CheckForUpdates: selfupdate.NewCheckForUpdatesUseCase(releasefiles.GitHub{Client: &http.Client{Timeout: 20 * time.Second}}, checks),
			ShowUpdateWay:   selfupdate.NewShowUpdateWayUseCase(executable, version),
			UpdateEverything: workflows.NewUpdateEverythingUseCase(showCheck,
				selfupdate.NewUpdateQbsUseCase(releasefiles.GitHub{Client: http.DefaultClient}, executable, version),
				selfupdate.NewHandOverUpdateUseCase(executable)),
			StartSuccessor: overview.NewStartSuccessorUseCase(successor),
		},
		OpenPage:        openPage(),
		OpenWindow:      overview.NewOpenWindowUseCase(desktop, overviewfiles.Browser{}),
		HoldFolder:      overview.NewHoldFolderUseCase(records),
		FindApp:         overview.NewFindAppUseCase(instances, records, usual),
		FindCurrentApp:  overview.NewFindCurrentAppUseCase(instances, records, usual),
		TakePlace:       overview.NewTakePlaceUseCase(successor),
		RecordApp:       overview.NewRecordAppUseCase(instances, records),
		AddIcon:         overview.NewAddIconUseCase(desktop, releasefiles.GitHub{Client: http.DefaultClient}, version),
		Address:         address,
		ReadKey:         overview.NewReadKeyUseCase(overviewfiles.UserKey{}),
		CheckConnection: overview.NewCheckConnectionUseCase(overviewfiles.Connections{}),
	}
	settings, notesFolder := filepath.Join(home, ".config", "qbs"), func() string {
		notes, _ := projectfiles.Settings{Home: home}.NotesFolders()
		return notes
	}
	commands.DefaultProjects = filepath.Join(home, "Projects")
	// In WSL the desktop is that of Windows, where qbs app --icon puts the icon.
	if runtime.GOOS == "linux" && os.Getenv("WSL_DISTRO_NAME") == "" {
		installation := overviewfiles.UserInstallation{Desktop: desktop, Settings: settings, NotesFolder: notesFolder}
		commands.InstallForUser = overview.NewInstallForUserUseCase(installation)
		commands.UninstallQbs = overview.NewUninstallForUserUseCase(installation)
		commands.ShowSandboxes, commands.BySudo = sandboxes.ShowSandboxes, executable.BySudo()
	}
	if runtime.GOOS == "windows" {
		installation := overviewfiles.Installation{Name: installName, Desktop: desktop, Settings: settings, NotesFolder: notesFolder}
		commands.ShowInstallation = overview.NewShowInstallationUseCase(installation)
		commands.ShowBox = overview.NewShowBoxUseCase(overviewfiles.Boxes{})
		progress := &overviewfiles.Progress{}
		commands.ShowProgress = overview.NewShowProgressUseCase(progress)
		commands.SwitchOnSandboxes = sandboxes.SwitchOnSandboxes
		commands.AddWebView = overview.NewAddWebViewUseCase(overviewfiles.WebView{Client: http.DefaultClient})
		commands.InstallQbs = overview.NewInstallQbsUseCase(installation, releasefiles.GitHub{Client: &http.Client{Transport: progress.Counted(http.DefaultTransport)}}, version, runtime.GOARCH)
		commands.UninstallQbs = overview.NewUninstallQbsUseCase(installation)
	}
	return commands
}

// appRecords keeps where the qbs for each folder listens.
func appRecords() overviewfiles.Records {
	home, _ := os.UserHomeDir()
	return overviewfiles.Records{Dir: filepath.Join(home, ".config", "qbs", "apps")}
}

// findWork asks the qbs apps that run, the one at address too, who is at work in them.
func findWork(address string) overview.FindWorkUseCase {
	_, usual, _ := net.SplitHostPort(address)
	return overview.NewFindWorkUseCase(overviewfiles.Instances{Key: appKey}, appRecords(), usual)
}

// appKey is the user's own, so it stays the same when qbs starts again.
var appKey = overviewfiles.UserKey{}.Key

// projectStore has the projects in folder.
func projectStore(folder string, findNotes overviewdomain.FindNotes) overviewfiles.Store {
	home, _ := os.UserHomeDir()
	return overviewfiles.Store{Folder: folder, FindNotes: findNotes, FindLooseNotes: notes.NewFindLooseNotesUseCase(notesDisk()), Removed: filepath.Join(home, ".config", "qbs", "removed")}
}

// keepingNewMemories has Claude keep what it remembers about a new project with its notes.
func keepingNewMemories() notes.KeepMemoriesUseCase {
	claude := claudeSettings()
	return notes.NewKeepMemoriesUseCase(notesDisk(), claude.Moves, claude, true, true)
}

// overviewPage wires the Overview page to the projects in folder.
func overviewPage(initWorkspace workflows.InitWorkspace, findBacklog workflows.FindBacklog, findNotes overviewdomain.FindNotes, folder string, sandboxes sandboxCases, lanes laneCases) overviewpage.Page {
	home, _ := os.UserHomeDir()
	shelf := notesDisk()
	store := projectStore(folder, findNotes)
	settings := projectfiles.Settings{Home: home}
	// The automatic save keeps its note in the folder it saves.
	saving := overviewfiles.SavingNotes(settings.NotesFolders)
	disk, checkout := projectfiles.Disk{Folder: folder, Settings: settings}, projectfiles.Checkout{}
	ownGit := releasefiles.NewOwnGit(home)
	ours, forgejo := sandboxes.Forgejo, forgejoHost(sandboxes)
	github := projectfiles.GitHub{Settings: settings}
	connectForgejo, restForgejo := making.NewConnectForgejoUseCase(forgejo), forgejocases.NewRestForgejoUseCase(ours, forgejo)
	changing, writing := &sync.Mutex{}, &sync.Mutex{}
	versions := &notefiles.Histories{Dir: shelf.Versions(), Folder: folder, FindNotes: findNotes, Disk: shelf}
	looseNotes := func() (notefiles.KeptFiles, error) {
		history, err := versions.Loose()
		if err != nil {
			return notefiles.KeptFiles{}, err
		}
		files, err := shelf.LooseFiles(writing)
		return notefiles.KeptFiles{Files: files, History: history}, err
	}
	editable := func(name string) (notefiles.KeptFiles, error) {
		if name == overviewdomain.Loose {
			return looseNotes()
		}
		history, err := versions.Of(name)
		if err != nil {
			return notefiles.KeptFiles{}, err
		}
		found, err := findNotes.Execute(filepath.Join(folder, name))
		return notefiles.KeptFiles{Files: notefiles.Files{Folders: found.Folders, Writing: writing}, History: history}, err
	}
	bring := bringing(folder, store, sandboxes)
	servers := map[notesdomain.SavingPlace]notesdomain.Server{notesdomain.InForgejo: projectfiles.NotesInForgejo{Forgejo: forgejo}, notesdomain.OnGitHub: projectfiles.NotesOnGitHub{GitHub: github}}
	there := map[notesdomain.SavingPlace]notesdomain.SavedThere{notesdomain.InForgejo: projectfiles.NotesInForgejo{Forgejo: forgejo}, notesdomain.OnGitHub: projectfiles.NotesOnGitHub{GitHub: github}}
	targets, saves := &notefiles.Targets{Path: filepath.Join(home, ".config", "qbs", "saving.json")}, &sync.Mutex{}
	workers := lanes.page(store)
	// Both save, and a page says why either failed.
	reports := &projectfiles.Reports{}
	showForgejo := forgejocases.NewShowForgejoUseCase(ours, forgejo)
	startForgejo := overviewpage.NewStarter(workflows.NewStartForgejoUseCase(sandboxes.ShowSandboxes, sandboxes.SetUpSandboxes, forgejocases.NewSetUpForgejoUseCase(ours, forgejo), connectForgejo))
	saveInForgejo := workflows.NewSaveInForgejoUseCase(showForgejo, startForgejo, making.NewSaveProjectUseCase(checkout, forgejo, reports))
	copyCode := making.NewCopyCodeUseCase(checkout, forgejo, github, func() { time.Sleep(beforeLookingAgain) })
	return overviewpage.Page{
		Lanes: workers.Handler(), OpenLanes: workers.Open, CloseLanes: workers.Close,
		LeavingLanes: workers.AnnounceClosing.Execute, AtWork: workers.AtWork,
		Changing:          changing,
		ShowSetup:         making.NewShowSetupUseCase(disk, settings, projectfiles.Git{}, forgejo, github, bundled{sandboxes}, ownGit),
		GetGit:            making.NewGetGitUseCase(ownGit),
		ChooseCodeHome:    making.NewChooseCodeHomeUseCase(settings),
		ChangeNotesFolder: making.NewChangeNotesFolderUseCase(disk, settings),
		NameAuthor:        making.NewNameAuthorUseCase(disk, projectfiles.Git{}),
		ConnectForgejo:    workflows.NewUseOwnForgejoUseCase(connectForgejo, restForgejo),
		DisconnectForgejo: workflows.NewStopUsingForgejoUseCase(making.NewDisconnectForgejoUseCase(forgejo), restForgejo),
		ConnectGitHub:     making.NewConnectGitHubUseCase(github, settings, changing),
		DisconnectGitHub:  making.NewDisconnectGitHubUseCase(settings),
		Copies: overviewpage.CopySetup{
			Project: func(name string) (string, string, error) {
				project, err := store.Project(name)
				if err != nil {
					return "", "", err
				}
				return project.Dir, store.Profile(project).About, nil
			},
			ShowCopies:      making.NewShowCopiesUseCase(checkout, forgejo, github, bundled{sandboxes}, reports),
			SaveInForgejo:   saveInForgejo,
			CopyCode:        copyCode,
			StopCopy:        making.NewStopCopyUseCase(checkout, forgejo),
			SendBroughtWork: making.NewSendBroughtWorkUseCase(checkout, forgejo, codeFolders{store}, reports, workerMark),
		},
		CreateProject: workflows.NewCreateProjectUseCase(
			startForgejo,
			making.NewMakeHomeUseCase(disk, forgejo, github),
			making.NewMakeCodeUseCase(disk),
			making.NewHostCodeUseCase(checkout, forgejo, bundled{sandboxes}),
			making.NewHostCodeOnGitHubUseCase(checkout, github),
			copyCode,
			initWorkspace,
			keepingNewMemories(),
			overview.NewRestoreProjectUseCase(store),
			findBacklog,
			func(items string) workflows.ListItems { return listItemsIn(items) },
			func(items string) workflows.CreateItem {
				return backlog.NewCreateItemUseCase(backlogfiles.Store{Dir: items})
			},
		),
		KeepFirstStart: making.NewKeepFirstStartUseCase(settings),
		SigningIn:      lanes.signingIn(),
		LookAtOriginal: bring.look,
		BringInProject: bring.bringIn,
		LookForCopies: workflows.NewLookForCopiesUseCase(making.NewListRepositoriesUseCase(forgejo, github, projectfiles.Copies{Folder: folder}),
			notes.NewListSavedNotesUseCase(versions, there, targets)),
		BringBack: workflows.NewBringBackUseCase(bring.bringIn, making.NewMakeHomeUseCase(disk, forgejo, github), making.NewMakeCodeUseCase(disk),
			bring.keepMemories, overview.NewRestoreProjectUseCase(store), notes.NewPutNotesBackUseCase(versions, versions, there), saveInForgejo),
		ShowOverview:     overview.NewShowOverviewUseCase(store, work{}, saving),
		SearchEverything: overview.NewSearchEverythingUseCase(store, work{}),
		ReadItem:         overview.NewReadItemUseCase(store, work{}),
		ReadNote:         overview.NewReadNoteUseCase(store),
		ListReleases:     overview.NewListReleasesUseCase(store, overviewfiles.Tags{}),
		OpenFile:         overview.NewOpenFileUseCase(store),
		RemoveProject:    lanes.removeProject(store),
		RestoreProject:   overview.NewRestoreProjectUseCase(store),
		MoveNotes: func(name string) (string, overviewpage.NoteMover, error) {
			project, err := store.Project(name)
			disk, moves := notesDisk(), noteMoves()
			return project.Dir, overviewpage.NoteMover{
				ShowMove:      notes.NewShowMoveUseCase(disk, moves, time.Now),
				MoveNotes:     notes.NewMoveNotesUseCase(disk, moves),
				MoveNotesBack: notes.NewMoveNotesBackUseCase(disk, moves),
				LetOldNotesGo: notes.NewLetOldNotesGoUseCase(disk, moves),
			}, err
		},
		Memories: func(name string) (string, overviewpage.MemoryKeeper, error) {
			project, err := store.Project(name)
			disk, claude := notesDisk(), claudeSettings()
			return project.Dir, overviewpage.MemoryKeeper{
				ShowMemories:     notes.NewShowMemoriesUseCase(disk, claude.Moves, claude, time.Now),
				KeepMemories:     notes.NewKeepMemoriesUseCase(disk, claude.Moves, claude, false, false),
				UseOldMemories:   notes.NewUseOldMemoriesUseCase(disk, claude.Moves, claude),
				LetOldMemoriesGo: notes.NewLetOldMemoriesGoUseCase(disk, claude.Moves, claude),
			}, err
		},
		Sandboxes: overviewpage.SandboxSetup{
			ShowSandboxes:     sandboxes.ShowSandboxes,
			SetUpSandboxes:    sandboxes.SetUpSandboxes,
			RemoveSandboxes:   sandboxes.RemoveSandboxes,
			ChangeSandboxSize: sandboxes.ChangeSandboxSize,
		},
		Forgejo: overviewpage.ForgejoSetup{
			ShowForgejo:           showForgejo,
			StartForgejo:          startForgejo,
			ReadForgejoPassword:   forgejocases.NewReadForgejoPasswordUseCase(ours),
			ChangeForgejoPassword: forgejocases.NewChangeForgejoPasswordUseCase(ours),
			KeepForgejo:           forgejocases.NewKeepForgejoUseCase(ours, forgejo),
			LeaveForgejo:          forgejocases.NewLeaveForgejoUseCase(ours),
			HandOverForgejo:       forgejocases.NewHandOverForgejoUseCase(ours),
		},
		EditNotes: func(name string) (overviewpage.NoteEditor, error) {
			if name == overviewdomain.Loose {
				files, err := looseNotes()
				return noteEditor(files), err
			}
			project, err := store.Project(name)
			if err != nil {
				return overviewpage.NoteEditor{}, err
			}
			files, err := editable(name)
			if err != nil {
				return overviewpage.NoteEditor{}, err
			}
			editor := noteEditor(files)
			loose, err := looseNotes()
			if err != nil {
				return overviewpage.NoteEditor{}, err
			}
			editor.MoveNote = notes.NewMoveNoteUseCase(loose, files)
			if project.Folders["backlog"] != "" {
				editor.MakeItemOfNote = workflows.NewMakeItemOfNoteUseCase(notes.NewOpenNoteUseCase(loose),
					backlog.NewCreateItemUseCase(backlogfiles.Store{Dir: itemsDir(project)}), notes.NewDeleteNoteUseCase(loose))
			}
			return editor, nil
		},
		Versions: func(name string) (overviewpage.NoteVersions, error) {
			files, err := editable(name)
			if err != nil {
				return overviewpage.NoteVersions{}, err
			}
			return overviewpage.NoteVersions{
				ListVersions:     notes.NewListVersionsUseCase(files.History),
				ReadVersion:      notes.NewReadVersionUseCase(files.History),
				CompareVersions:  notes.NewCompareVersionsUseCase(files.History),
				BringBackNote:    notes.NewBringBackNoteUseCase(files, files.History),
				ListDeletedNotes: notes.NewListDeletedNotesUseCase(files.History),
			}, nil
		},
		Saving: overviewpage.NoteSaving{
			SaveNotes:        notes.NewSaveNotesUseCase(versions, servers, targets, saves),
			ShowSaving:       notes.NewShowSavingUseCase(versions, servers, targets),
			TurnOnSaving:     notes.NewTurnOnSavingUseCase(versions, servers, targets),
			TurnOffSaving:    notes.NewTurnOffSavingUseCase(targets),
			ChooseOnline:     notes.NewChooseOnlineUseCase(versions),
			SettleLeftOut:    notes.NewSettleLeftOutUseCase(versions),
			BeginSavingAgain: notes.NewBeginSavingAgainUseCase(versions, servers, targets, saves),
		},
		KeepVersions:  notes.NewKeepVersionsUseCase(versions),
		ListLostNotes: notes.NewListLostNotesUseCase(versions),
		Board: func(name, base, home string) (http.Handler, error) {
			project, err := store.Project(name)
			if err != nil {
				return nil, err
			}
			if project.Folders["backlog"] == "" {
				return nil, fmt.Errorf("backlog of %s: %w", name, fs.ErrNotExist)
			}
			// Sub fails only on a path that is not valid, which this one is.
			items, specs := backlogfiles.Store{Dir: itemsDir(project)}, backlogfiles.Specs{Dir: project.Folders["specs"]}
			return backlogpage.Board{
				ListItems:  backlog.NewListItemsUseCase(items),
				CreateItem: backlog.NewCreateItemUseCase(items),
				UpdateItem: lanes.updateItemIn(project),
				ListSpecs:  backlog.NewListSpecsUseCase(specs),
				GetSpec:    backlog.NewGetSpecUseCase(specs),
				GetAsset:   backlog.NewGetAssetUseCase(backlogfiles.Images{Dir: project.Folders["backlog"]}),
			}.Handler(name, base, home), nil
		},
	}
}

// noteEditor changes the notes in files.
func noteEditor(files notesdomain.Files) overviewpage.NoteEditor {
	return overviewpage.NoteEditor{
		OpenNote:   notes.NewOpenNoteUseCase(files),
		SaveNote:   notes.NewSaveNoteUseCase(files),
		CreateNote: notes.NewCreateNoteUseCase(files),
		RenameNote: notes.NewRenameNoteUseCase(files),
		DeleteNote: notes.NewDeleteNoteUseCase(files),
	}
}

func itemsDir(project overviewdomain.Project) string {
	return filepath.Join(project.Folders["backlog"], "items")
}

// listItemsIn lists the items kept in dir.
func listItemsIn(dir string) backlog.ListItemsUseCase {
	return backlog.NewListItemsUseCase(backlogfiles.Store{Dir: dir})
}

// work reads the Overview page's items through the backlog feature.
type work struct{}

func (work) Items(project overviewdomain.Project) ([]overviewdomain.Item, error) {
	if project.Folders["backlog"] == "" {
		return nil, nil
	}
	listItems := listItemsIn(itemsDir(project))
	list, err := listItems.Execute()
	if list == nil && errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	items := make([]overviewdomain.Item, len(list))
	for i, item := range list {
		items[i] = overviewdomain.Item{
			Project: project.Name, ID: item["id"], Title: unquoted(item["title"]), Kind: item["kind"], Area: item["area"],
			Status: item["status"], Created: item["created"], WaitsOn: item["waits-on"], Text: item["body"],
		}
	}
	return items, err
}

// unquoted drops the quotes YAML needs around a title holding a colon. The
// backlog keeps them, so saving an item leaves its file as it was.
func unquoted(title string) string {
	if plain, err := strconv.Unquote(title); err == nil {
		return plain
	}
	return title
}

// openPage opens pages in the browser when a person is at the terminal. An agent
// or script running qbs app gets only the address.
func openPage() overviewcli.OpenPage {
	if info, err := os.Stdout.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil
	}
	return overview.NewOpenPageUseCase(overviewfiles.Browser{})
}
