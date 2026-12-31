package main

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/apourman/qbs"
	overviewpage "github.com/apourman/qbs/app/overview/presentation"
	backlogcli "github.com/apourman/qbs/cli/backlog/presentation"
	forgejocli "github.com/apourman/qbs/cli/forgejo/presentation"
	lanescli "github.com/apourman/qbs/cli/lanes/presentation"
	leftoverscli "github.com/apourman/qbs/cli/leftovers/presentation"
	notescli "github.com/apourman/qbs/cli/notes/presentation"
	projectscli "github.com/apourman/qbs/cli/projects/presentation"
	sandboxescli "github.com/apourman/qbs/cli/sandboxes/presentation"
	updatecli "github.com/apourman/qbs/cli/selfupdate/presentation"
	shared "github.com/apourman/qbs/cli/shared/presentation"
	skillscli "github.com/apourman/qbs/cli/skills/presentation"
	usagecli "github.com/apourman/qbs/cli/usage/presentation"
	agentfiles "github.com/apourman/qbs/core/agents/data"
	agents "github.com/apourman/qbs/core/agents/usecases"
	backlogfiles "github.com/apourman/qbs/core/backlog/data"
	backlogdomain "github.com/apourman/qbs/core/backlog/domain"
	backlog "github.com/apourman/qbs/core/backlog/usecases"
	forgejocases "github.com/apourman/qbs/core/forgejo/usecases"
	lanesdomain "github.com/apourman/qbs/core/lanes/domain"
	leftoverfiles "github.com/apourman/qbs/core/leftovers/data"
	leftovers "github.com/apourman/qbs/core/leftovers/usecases"
	notesfiles "github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/usecases"
	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overviewdomain "github.com/apourman/qbs/core/overview/domain"
	overviewcases "github.com/apourman/qbs/core/overview/usecases"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	executablefiles "github.com/apourman/qbs/core/selfupdate/data"
	selfupdatedomain "github.com/apourman/qbs/core/selfupdate/domain"
	selfupdate "github.com/apourman/qbs/core/selfupdate/usecases"
	releasefiles "github.com/apourman/qbs/core/shared/data"
	skillfiles "github.com/apourman/qbs/core/skills/data"
	skills "github.com/apourman/qbs/core/skills/usecases"
	usagelogs "github.com/apourman/qbs/core/usage/data"
	usagereport "github.com/apourman/qbs/core/usage/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
	workspacefiles "github.com/apourman/qbs/core/workspace/data/files"
	"github.com/apourman/qbs/core/workspace/data/git"
	"github.com/apourman/qbs/core/workspace/data/templates"
	workspace "github.com/apourman/qbs/core/workspace/usecases"
)

// version is set at build time with -ldflags "-X main.version=...". When QBS
// is installed with "go install ...@version", Go records the module version in
// the executable; use that value when no release-specific linker flag was
// supplied.
var version = "dev"

// installName is that of qbs's folder and icon on Windows. A test or a trial gives its
// build one of its own.
var installName = "qbs"

// usualAddress is where qbs app serves its page unless something else is there. Tests
// give their build one of their own, so that they leave this one alone.
var usualAddress = "127.0.0.1:4318"

func init() {
	// WSL passes 4318 on to the qbs in it, unless a program in Windows has that port: then a
	// browser there would find the qbs of Windows, which does not let it in.
	if runtime.GOOS == "windows" && usualAddress == "127.0.0.1:4318" {
		usualAddress = "127.0.0.1:4319"
	}
	if version != "dev" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return
	}
	version = strings.TrimPrefix(info.Main.Version, "v")
}

func main() {
	self, _ := os.Executable()
	args := arguments(runtime.GOOS, self, os.Args[1:])
	leaveTerminal(args)
	// Names from other people's files are in what qbs prints, so none of it
	// may steer the terminal.
	stdout, stderr := shared.Terminal(os.Stdout), shared.Terminal(os.Stderr)
	log.SetOutput(stderr) // the web server's own messages
	// Every part runs "git" by that name, so which one that is comes before all of them.
	home, _ := os.UserHomeDir()
	releasefiles.NewOwnGit(home).Use()
	if err := commands().Run(args, os.Stdin, stdout, stderr); err != nil {
		fmt.Fprintln(stderr, "qbs:", err)
		if errors.Is(err, updatecli.ErrPartFailed) {
			os.Exit(selfupdatedomain.PartFailed)
		}
		os.Exit(1)
	}
}

// arguments are those qbs was started with. The download that installs qbs, on Windows and on
// Linux, is qbs itself under the name qbs-setup, started without any.
func arguments(system, program string, args []string) []string {
	name := strings.ToLower(program[strings.LastIndexAny(program, `/\`)+1:])
	if (system == "windows" || system == "linux") && len(args) == 0 && strings.HasPrefix(name, "qbs-setup") {
		return []string{"setup"}
	}
	return args
}

// onlyBoxes reports whether args run what talks to its user in boxes alone.
func onlyBoxes(args []string) bool {
	return slices.Equal(args, []string{"setup"}) || slices.Equal(args, []string{"uninstall", "--ask"})
}

// commands wires the outbound adapters into the use cases the CLI runs.
func commands() Commands {
	skillDirs, skillStore := skillfiles.SkillDirs{}, skillfiles.Store{}
	repositories, canonical, disk := git.CLI{}, templates.Canonical{}, workspacefiles.Store{}
	findNotes, claude := notes.NewFindNotesUseCase(notesDisk()), claudeSettings()
	initWorkspace := workspace.NewInitWorkspaceUseCase(repositories, canonical, skillDirs, disk, findNotes)
	findBacklog := workspace.NewFindBacklogUseCase(repositories, disk, findNotes)
	compareSkills := skills.NewCompareSkillsUseCase(skillDirs, skillStore, qbs.BuiltinSkills())
	compareAgents := agents.NewCompareAgentsUseCase(agentfiles.BuiltinCatalog{}, agentfiles.HarnessDirs{}, agentfiles.Store{})
	compareInstructions := workspace.NewCompareInstructionsUseCase(canonical, workspacefiles.Harnesses{}, disk)
	syncSkills := skills.NewSyncSkillsUseCase(skillDirs, skillStore, qbs.BuiltinSkills())
	installAgents := agents.NewInstallAgentsUseCase(agentfiles.BuiltinCatalog{}, agentfiles.HarnessDirs{}, agentfiles.Store{})
	syncInstructions := workspace.NewSyncInstructionsUseCase(canonical, workspacefiles.Harnesses{}, disk)
	executable := executablefiles.Executable{Path: os.Executable}
	window, releases := &overviewfiles.InstalledWindow{}, releasefiles.GitHub{Client: http.DefaultClient}
	updateWindow := overviewcases.NewUpdateWindowUseCase(window, overviewfiles.Desktop{Notices: qbs.Notices}, releases, version)
	sandboxes := wireSandboxes()
	lanes := wireLanes(sandboxes)
	overview := overviewCommands(initWorkspace, findBacklog, findNotes, usualAddress, []overviewpage.ComparePart{compareSkills, compareAgents, compareInstructions}, executable, sandboxes, lanes)
	forgejo := forgejoHost(sandboxes)
	return Commands{
		Forgejo:          forgejocli.Commands{ReadForgejoKey: forgejocases.NewReadForgejoKeyUseCase(sandboxes.Forgejo, forgejo, forgejo)},
		Version:          version,
		ClearReplacedQbs: selfupdate.NewClearReplacedQbsUseCase(executable),
		InitWorkspace:    initWorkspace,
		Skills: skillscli.Commands{
			ImportSkills:     skills.NewImportSkillsUseCase(skillDirs, skillStore),
			ListSkills:       skills.NewListSkillsUseCase(skillDirs, skillStore),
			SyncSkills:       syncSkills,
			RemoveSkill:      skills.NewRemoveSkillUseCase(skillDirs, skillStore),
			InstallAgents:    installAgents,
			SyncInstructions: syncInstructions,
		},
		Backlog: backlogcli.Commands{
			FindBacklog: findBacklog,
			CreateItem:  func(dir string) backlogcli.CreateItem { return backlog.NewCreateItemUseCase(itemsIn(dir)) },
			Write: func(root, dir string) backlogcli.Writing {
				store := itemsIn(dir)
				return backlogcli.Writing{
					ListItems: backlog.NewListItemsUseCase(store), AddToItem: backlog.NewAddToItemUseCase(store),
					// In a sandbox no lane is known here, and the qbs on the computer takes no change of a status.
					UpdateItem: backlog.NewUpdateItemUseCase(store, lanes.askLane(overviewdomain.Project{Name: filepath.Base(root), Dir: root})),
				}
			},
			OpenBoard: overview.Board,
		},
		Overview: overview,
		Projects: projectscli.Commands{
			FindProject: workspace.NewFindProjectUseCase(repositories),
			SaveProject: saveProject(sandboxes),
			Bringing: func(folder string) (projectscli.LookAtOriginal, projectscli.BringInProject) {
				bring := bringing(folder, projectStore(folder, findNotes), sandboxes)
				return bring.look, bring.bringIn
			},
		},
		Notes: notescli.Commands{
			FindProject:   workspace.NewFindProjectUseCase(repositories),
			FindNotes:     findNotes,
			ShowMove:      notes.NewShowMoveUseCase(notesDisk(), noteMoves(), time.Now),
			MoveNotes:     notes.NewMoveNotesUseCase(notesDisk(), noteMoves()),
			MoveNotesBack: notes.NewMoveNotesBackUseCase(notesDisk(), noteMoves()),
			LetOldNotesGo: notes.NewLetOldNotesGoUseCase(notesDisk(), noteMoves()),
			Memories: notescli.Memories{
				ShowMemories:     notes.NewShowMemoriesUseCase(notesDisk(), claude.Moves, claude, time.Now),
				KeepMemories:     notes.NewKeepMemoriesUseCase(notesDisk(), claude.Moves, claude, false, false),
				UseOldMemories:   notes.NewUseOldMemoriesUseCase(notesDisk(), claude.Moves, claude),
				LetOldMemoriesGo: notes.NewLetOldMemoriesGoUseCase(notesDisk(), claude.Moves, claude),
			},
		},
		Sandboxes: sandboxescli.Commands{ShowSandboxes: sandboxes.ShowSandboxes, SetUpSandboxes: sandboxes.SetUpSandboxes, RemoveSandboxes: sandboxes.RemoveSandboxes},
		Workers:   lanescli.Commands{Agents: lanes.signInCommands(), Terminal: lanesdomain.Terminal{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}},
		Leftovers: leftoverscli.Commands{
			CleanLeftovers: func(dir string) (leftoverscli.CleanLeftovers, error) {
				store, err := leftoverfiles.Open(dir, sessionTemp(), findNotes)
				return leftovers.NewCleanLeftoversUseCase(store), err
			},
			WSL: leftoverfiles.WSL(),
		},
		Usage: usagecli.Commands{ReportUsage: usagereport.NewReportUsageUseCase(usagelogs.Logs{})},
		Update: updatecli.Commands{
			UpdateQbs:      selfupdate.NewUpdateQbsUseCase(releases, executable, version),
			HandOverUpdate: selfupdate.NewHandOverUpdateUseCase(executable),
			FinishUpdate:   workflows.NewFinishUpdateUseCase(updateWindow, compareSkills, syncSkills, compareAgents, installAgents, compareInstructions, syncInstructions),
			Synced:         []updatecli.ComparePart{compareSkills, compareAgents, compareInstructions},
			ShowWindow:     overviewcases.NewShowWindowUseCase(window, version),
			FindWork:       findWork(usualAddress),
			Input:          os.Stdin,
		},
	}
}

// itemsIn keeps the items in dir. In a worker's sandbox the qbs on the computer writes them.
func itemsIn(dir string) backlogdomain.Store {
	home, _ := os.UserHomeDir()
	store, desk := backlogfiles.Store{Dir: dir}, filepath.Join(home, path.Base(lanesdomain.Desk))
	if info, err := os.Stat(desk); err == nil && info.IsDir() {
		return backlogfiles.Desk{Store: store, Asking: desk}
	}
	return store
}

// notesDisk looks for notes on this computer, in the notes folder the user chose on the
// Setup page and those they moved from as well.
func notesDisk() notesfiles.Disk {
	home, _ := os.UserHomeDir()
	settings := projectfiles.Settings{Home: home}
	return notesfiles.Disk{Home: home, NotesFolders: func() ([]string, error) {
		chosen, err := settings.Settings()
		if err != nil {
			return nil, err
		}
		return append([]string{chosen.Notes}, chosen.EarlierNotes...), nil
	}}
}

// noteMoves moves notes on this computer, and remembers there what it moved.
func noteMoves() notesfiles.Moves {
	disk := notesDisk()
	return notesfiles.Moves{Disk: disk, Dir: filepath.Join(disk.Home, ".config", "qbs", "moves")}
}

// claudeSettings has Claude keep a project's memories elsewhere, and remembers there what it
// changed and copied.
func claudeSettings() notesfiles.ClaudeSettings {
	disk := notesDisk()
	moves := notesfiles.Moves{Disk: disk, Dir: filepath.Join(disk.Home, ".config", "qbs", "memories")}
	return notesfiles.ClaudeSettings{Moves: moves, EachTree: runtime.GOOS == "windows"}
}

// sessionTemp is where Claude Code keeps the temp files of its sessions.
func sessionTemp() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(cmp.Or(os.Getenv("CLAUDE_CODE_TMPDIR"), os.TempDir()), "claude")
	}
	return filepath.Join(cmp.Or(os.Getenv("CLAUDE_CODE_TMPDIR"), "/tmp"), fmt.Sprintf("claude-%d", os.Getuid()))
}
