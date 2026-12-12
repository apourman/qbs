package main

import (
	"fmt"
	"os"

	"github.com/apourman/qbs"
	"github.com/apourman/qbs/internal/adapters/in/cli"
	"github.com/apourman/qbs/internal/adapters/out/agentfiles"
	"github.com/apourman/qbs/internal/adapters/out/backlogfiles"
	"github.com/apourman/qbs/internal/adapters/out/git"
	"github.com/apourman/qbs/internal/adapters/out/skillfiles"
	"github.com/apourman/qbs/internal/adapters/out/templates"
	"github.com/apourman/qbs/internal/app/backlog"
)

func main() {
	if err := commands().Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "qbs:", err)
		os.Exit(1)
	}
}

// commands wires the outbound adapters into the CLI.
func commands() cli.Commands {
	return cli.Commands{
		Repository: func(dir string) (cli.Repository, error) {
			repo, err := git.Detect(dir)
			return cli.Repository{Root: repo.Root, CommonDir: repo.CommonDir}, err
		},
		Tracked:       git.TrackedPaths,
		Template:      templates.Read,
		SkillDirs:     skillfiles.Dirs,
		SkillStore:    skillfiles.Store{},
		BuiltinSkills: qbs.BuiltinSkills(),
		AgentCatalog:  agentfiles.Canonical,
		AgentDirs:     agentfiles.Dirs,
		AgentStore:    agentfiles.Store{},
		Backlog:       func(dir string) backlog.Store { return backlogfiles.Store{Dir: dir} },
	}
}
