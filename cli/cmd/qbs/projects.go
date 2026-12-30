package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	overviewfiles "github.com/apourman/qbs/core/overview/data"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	making "github.com/apourman/qbs/core/projects/usecases"
)

// canRunForgejo says whether this computer can run the Forgejo that comes with qbs: "" leaves
// that to the computer, and tests, whose computers differ, set "yes" or "no".
var canRunForgejo = ""

// workerMark is in the message of every commit that holds brought work.
const workerMark = lanes.ByWorker

// forgejoHost is the Forgejo that Git's settings name, which can be the one that comes with
// qbs and runs in sandboxes.
func forgejoHost(sandboxes sandboxCases) projectfiles.Forgejo {
	home, _ := os.UserHomeDir()
	ours := sandboxes.Forgejo
	program, _ := os.Executable()
	return projectfiles.Forgejo{TokenFile: filepath.Join(home, ".config", "qbs", "forgejo-token"), Usual: usualForgejo,
		SignsIn: runtime.GOOS == "windows", WithoutSSH: ours.At, Absent: func(address string) bool {
			return ours.Absent(context.Background(), address)
		}, Program: program, Home: os.Getenv("QBS_HOME")}
}

// bundled is the Forgejo that comes with qbs, as new projects ask about it.
type bundled struct{ sandboxCases }

func (b bundled) Address() string {
	account, err := b.Forgejo.Account()
	if err != nil {
		return ""
	}
	return account.Address()
}

func (b bundled) Possible() bool {
	return canRunForgejo == "yes" || canRunForgejo == "" && b.maker.Lacks() == ""
}

// codeFolders are those of the projects on Home.
type codeFolders struct{ store overviewfiles.Store }

func (c codeFolders) Folders() ([]string, error) {
	projects, err := c.store.Projects()
	var folders []string
	for _, project := range projects {
		if !project.Removed {
			folders = append(folders, project.Dir)
		}
	}
	return folders, err
}

// saveProject saves a project that there is, for the command and for its page.
func saveProject(sandboxes sandboxCases) making.SaveProjectUseCase {
	return making.NewSaveProjectUseCase(projectfiles.Checkout{}, forgejoHost(sandboxes), &projectfiles.Reports{})
}
