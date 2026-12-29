package main

import (
	"cmp"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/apourman/qbs"
	usagecli "github.com/apourman/qbs/cli/usage/presentation"
	usagelogs "github.com/apourman/qbs/core/usage/data"
	usagereport "github.com/apourman/qbs/core/usage/usecases"
	agentfiles "github.com/apourman/qbs/qbs/agents/data"
	agents "github.com/apourman/qbs/qbs/agents/usecases"
	backlogfiles "github.com/apourman/qbs/qbs/backlog/data"
	backlogcli "github.com/apourman/qbs/qbs/backlog/presentation"
	backlog "github.com/apourman/qbs/qbs/backlog/usecases"
	leftoverfiles "github.com/apourman/qbs/qbs/leftovers/data"
	leftoverscli "github.com/apourman/qbs/qbs/leftovers/presentation"
	leftovers "github.com/apourman/qbs/qbs/leftovers/usecases"
	executablefiles "github.com/apourman/qbs/qbs/selfupdate/data"
	selfupdate "github.com/apourman/qbs/qbs/selfupdate/usecases"
	releasefiles "github.com/apourman/qbs/qbs/shared/data"
	web "github.com/apourman/qbs/qbs/shared/presentation"
	skillfiles "github.com/apourman/qbs/qbs/skills/data"
	skillscli "github.com/apourman/qbs/qbs/skills/presentation"
	skills "github.com/apourman/qbs/qbs/skills/usecases"
	workspacefiles "github.com/apourman/qbs/qbs/workspace/data/files"
	"github.com/apourman/qbs/qbs/workspace/data/git"
	"github.com/apourman/qbs/qbs/workspace/data/templates"
	workspace "github.com/apourman/qbs/qbs/workspace/usecases"
)

// version is set at build time with -ldflags "-X main.version=...". When QBS
// is installed with "go install ...@version", Go records the module version in
// the executable; use that value when no release-specific linker flag was
// supplied.
var version = "dev"

// usualAddress is where qbs app serves its page unless something else is there. Tests
// give their build one of their own, so that they leave this one alone.
var usualAddress = "127.0.0.1:4318"

func init() {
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
	// Names from other people's files are in what qbs prints, so none of it
	// may steer the terminal.
	stdout, stderr := web.Terminal(os.Stdout), web.Terminal(os.Stderr)
	log.SetOutput(stderr) // the web server's own messages
	if err := commands().Run(os.Args[1:], os.Stdin, stdout, stderr); err != nil {
		fmt.Fprintln(stderr, "qbs:", err)
		os.Exit(1)
	}
}

// commands wires the outbound adapters into the use cases the CLI runs.
func commands() Commands {
	skillDirs, skillStore := skillfiles.SkillDirs{}, skillfiles.Store{}
	repositories, canonical, disk := git.CLI{}, templates.Canonical{}, workspacefiles.Store{}
	initWorkspace := workspace.NewInitWorkspaceUseCase(repositories, canonical, skillDirs, disk)
	findBacklog := workspace.NewFindBacklogUseCase(repositories, disk)
	overview := overviewCommands(initWorkspace, findBacklog, usualAddress)
	return Commands{
		Version:       version,
		InitWorkspace: initWorkspace,
		Skills: skillscli.Commands{
			ImportSkills:     skills.NewImportSkillsUseCase(skillDirs, skillStore),
			ListSkills:       skills.NewListSkillsUseCase(skillDirs, skillStore),
			SyncSkills:       skills.NewSyncSkillsUseCase(skillDirs, skillStore, qbs.BuiltinSkills()),
			RemoveSkill:      skills.NewRemoveSkillUseCase(skillDirs, skillStore),
			InstallAgents:    agents.NewInstallAgentsUseCase(agentfiles.BuiltinCatalog{}, agentfiles.HarnessDirs{}, agentfiles.Store{}),
			SyncInstructions: workspace.NewSyncInstructionsUseCase(canonical, workspacefiles.Harnesses{}, disk),
		},
		Backlog: backlogcli.Commands{
			FindBacklog: findBacklog,
			CreateItem: func(dir string) backlogcli.CreateItem {
				return backlog.NewCreateItemUseCase(backlogfiles.Store{Dir: dir})
			},
			OpenBoard: overview.Board,
		},
		Overview: overview,
		Leftovers: leftoverscli.Commands{
			CleanLeftovers: func(dir string) (leftoverscli.CleanLeftovers, error) {
				store, err := leftoverfiles.Open(dir, sessionTemp())
				return leftovers.NewCleanLeftoversUseCase(store), err
			},
			WSL: leftoverfiles.WSL(),
		},
		Usage:     usagecli.Commands{ReportUsage: usagereport.NewReportUsageUseCase(usagelogs.Logs{})},
		UpdateQbs: selfupdate.NewUpdateQbsUseCase(releasefiles.GitHub{Client: http.DefaultClient}, executablefiles.Executable{Path: os.Executable}),
	}
}

// sessionTemp is where Claude Code keeps the temp files of its sessions.
func sessionTemp() string {
	return filepath.Join(cmp.Or(os.Getenv("CLAUDE_CODE_TMPDIR"), "/tmp"), fmt.Sprintf("claude-%d", os.Getuid()))
}
