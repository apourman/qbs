package main

import (
	"cmp"
	"os"
	"path/filepath"

	sandboxfiles "github.com/apourman/qbs/core/sandboxes/data"
	sandboxes "github.com/apourman/qbs/core/sandboxes/usecases"
	files "github.com/apourman/qbs/core/shared/data"
)

// sandboxCases are the use cases about sandboxes, which the commands and Setup share.
type sandboxCases struct {
	Show       sandboxes.ShowSandboxesUseCase
	SetUp      sandboxes.SetUpSandboxesUseCase
	Remove     sandboxes.RemoveSandboxesUseCase
	ChangeSize sandboxes.ChangeSandboxSizeUseCase
}

// wireSandboxes keeps sandboxes beside the skills, in the user's own folder.
func wireSandboxes() sandboxCases {
	home, _ := os.UserHomeDir()
	made := files.Microsandbox{Dir: filepath.Join(cmp.Or(os.Getenv("QBS_HOME"), filepath.Join(home, ".qbs")), "sandboxes")}
	maker, computer := sandboxfiles.NewMaker(made), sandboxfiles.Computer{}
	sizes := sandboxfiles.Sizes{Path: filepath.Join(home, ".config", "qbs", "sandboxes.json")}
	return sandboxCases{
		Show:       sandboxes.NewShowSandboxesUseCase(maker, made, sizes),
		SetUp:      sandboxes.NewSetUpSandboxesUseCase(maker, made, computer),
		Remove:     sandboxes.NewRemoveSandboxesUseCase(maker),
		ChangeSize: sandboxes.NewChangeSandboxSizeUseCase(sizes, computer),
	}
}
