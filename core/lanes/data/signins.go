package data

import (
	"os"
	"path/filepath"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// SignIns is the one place that says where the agents' own commands keep their sign-ins and
// conversations: a folder on this computer for each agent, which every worker's sandbox gets.
// qbs makes the folder, and never looks at what is in it.
//
// Backlog 248 is to split them by project, here.
type SignIns struct{ Dir string }

const (
	claudeSignIn = "claude"
	// signInInside is where a sandbox has it.
	signInInside = "/sign-in/" + claudeSignIn
)

// folders are what a sandbox gets to have them. A sandbox that is kept has those it was made with.
func (s SignIns) folders() ([]shared.SharedFolder, error) {
	here := filepath.Join(s.Dir, claudeSignIn)
	if err := os.MkdirAll(here, 0o700); err != nil {
		return nil, err
	}
	return []shared.SharedFolder{{Here: here, Inside: signInInside, Write: true}}, nil
}
