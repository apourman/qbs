package data

import (
	"errors"
	"os"
	"path/filepath"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// SignIns is the one place that says where the agents' own commands keep their sign-ins and
// conversations: a folder on this computer for each agent, which every worker's sandbox gets.
// qbs makes the folder, and never looks at what is in it. The conversations of chats are in
// one for each project, which no other sandbox gets.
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

// conversations is where Claude keeps them, below the folder of the sign-in.
const conversations = "projects"

// chatFolders are what the sandbox of a chat gets. Its conversations are not among those that
// workers can read and write: one of them could otherwise put words into the user's mouth.
func (s SignIns) chatFolders(project lanes.Project) ([]shared.SharedFolder, error) {
	folders, err := s.folders()
	if err != nil {
		return nil, err
	}
	own := filepath.Join(s.Dir, claudeSignIn+"-chats", project.ChatSandbox())
	if err := errors.Join(os.MkdirAll(own, 0o700), os.MkdirAll(filepath.Join(folders[0].Here, conversations), 0o700)); err != nil {
		return nil, err
	}
	// It lies over the workers' own, so it comes after the folder that holds those.
	return append(folders, shared.SharedFolder{Here: own, Inside: signInInside + "/" + conversations, Write: true}), nil
}
