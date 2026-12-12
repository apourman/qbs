package main

import (
	"fmt"
	"os"

	"github.com/apourman/qbs"
	"github.com/apourman/qbs/internal/adapters/in/cli"
	"github.com/apourman/qbs/internal/adapters/out/agentfiles"
	"github.com/apourman/qbs/internal/adapters/out/backlogfiles"
	"github.com/apourman/qbs/internal/adapters/out/git"
	"github.com/apourman/qbs/internal/adapters/out/selfupdate"
	"github.com/apourman/qbs/internal/adapters/out/skillfiles"
	"github.com/apourman/qbs/internal/adapters/out/templates"
	"github.com/apourman/qbs/internal/adapters/out/workspacefiles"
	"github.com/apourman/qbs/internal/app/agents"
	"github.com/apourman/qbs/internal/app/backlog"
	"github.com/apourman/qbs/internal/app/skills"
	"github.com/apourman/qbs/internal/app/workspace"
)

func main() {
	if err := commands().Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "qbs:", err)
		os.Exit(1)
	}
}

// commands wires the outbound adapters into the use cases the CLI runs.
func commands() cli.Commands {
	return cli.Commands{
		Workspace: workspace.Service{
			Repository: func(dir string) (workspace.Repository, error) {
				repo, err := git.Detect(dir)
				return workspace.Repository{Root: repo.Root, CommonDir: repo.CommonDir}, err
			},
			Tracked:          git.TrackedPaths,
			Template:         templates.Read,
			SkillDirs:        skillfiles.Dirs,
			InstructionFiles: workspacefiles.InstructionFiles,
			Store:            workspacefiles.Store{},
		},
		Skills: func() (skills.Catalog, error) {
			root, targets, err := skillfiles.Dirs()
			return skills.Catalog{Root: root, Targets: targets, Store: skillfiles.Store{}}, err
		},
		BuiltinSkills: qbs.BuiltinSkills(),
		Agents:        agents.Installer{Catalog: agentfiles.Canonical, Dirs: agentfiles.Dirs, Store: agentfiles.Store{}},
		Backlog:       func(dir string) backlog.Store { return backlogfiles.Store{Dir: dir} },
		Update:        selfupdate.Update,
	}
}
