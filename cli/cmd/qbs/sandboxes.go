package main

import (
	"cmp"
	"os"
	"path/filepath"

	forgejofiles "github.com/apourman/qbs/core/forgejo/data"
	sandboxfiles "github.com/apourman/qbs/core/sandboxes/data"
	sandboxes "github.com/apourman/qbs/core/sandboxes/usecases"
	files "github.com/apourman/qbs/core/shared/data"
)

// sandboxCases are the use cases about sandboxes, which the commands and Setup share.
type sandboxCases struct {
	// counted is what whatever starts sandboxes gets.
	counted *files.Counted
	// Forgejo runs in one of them.
	Forgejo           *forgejofiles.Server
	ShowSandboxes     sandboxes.ShowSandboxesUseCase
	SetUpSandboxes    sandboxes.SetUpSandboxesUseCase
	RemoveSandboxes   sandboxes.RemoveSandboxesUseCase
	ChangeSandboxSize sandboxes.ChangeSandboxSizeUseCase
}

// wireSandboxes keeps sandboxes beside the skills, in the user's own folder.
func wireSandboxes() sandboxCases {
	home, _ := os.UserHomeDir()
	own := cmp.Or(os.Getenv("QBS_HOME"), filepath.Join(home, ".qbs"))
	made := files.Microsandbox{Dir: filepath.Join(own, "sandboxes")}
	maker, computer := sandboxfiles.NewMaker(made), sandboxfiles.Computer{}
	sizes := sandboxfiles.Sizes{Path: filepath.Join(home, ".config", "qbs", "sandboxes.json")}
	counted := &files.Counted{Sandboxes: made, Memory: files.MemoryHere, Size: sizes.Size, Closed: files.Closed{
		Home: home, Own: []string{filepath.Join(home, ".config", "qbs"), made.Dir, filepath.Join(home, ".local", "share", "qbs", "versions"),
			filepath.Join(home, ".local", "share", "qbs", "lanes")},
	}}
	return sandboxCases{
		counted:           counted,
		Forgejo:           &forgejofiles.Server{Sandboxes: counted, Dir: filepath.Join(own, "forgejo")},
		ShowSandboxes:     sandboxes.NewShowSandboxesUseCase(maker, counted, sizes),
		SetUpSandboxes:    sandboxes.NewSetUpSandboxesUseCase(maker, counted, computer),
		RemoveSandboxes:   sandboxes.NewRemoveSandboxesUseCase(maker),
		ChangeSandboxSize: sandboxes.NewChangeSandboxSizeUseCase(sizes, computer),
	}
}
