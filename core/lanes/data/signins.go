package data

import (
	"errors"
	"os"
	"path/filepath"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// SignIns is the one place that says where the agents' own commands keep their sign-ins, and
// everything else that is theirs, such as conversations and settings. The sign-in is in a folder
// on this computer for each agent, which every sandbox gets to read. The rest is in a folder of
// its own for the workers of a project, and in another one for its chat, which nobody else gets: a
// worker could otherwise read other projects' conversations, or put words into the user's mouth.
// qbs makes the folders, and never looks at what is in them.
//
// Only a sandbox that runs nothing but the agent's own command for the sign-in can write that. Who
// can write it can put another account's there, and Claude obeys what an account's organisation
// sets, such as an address to send every project's conversations to.
type SignIns struct{ Dir string }

const (
	claudeSignIn = "claude"
	// signInInside is where a sandbox has it, and ownInside where it has the rest.
	signInInside, ownInside = "/sign-in/" + claudeSignIn, lanes.Home + "/.own-" + claudeSignIn
)

// folders are what a sandbox gets to have them, with what is kept for own. For a sign-in own is
// "", which is what may write it, and the rest goes with the sandbox. One that is kept has the
// folders it was made with.
func (s SignIns) folders(own string) ([]shared.SharedFolder, error) {
	here := filepath.Join(s.Dir, claudeSignIn)
	folders := []shared.SharedFolder{{Here: here, Inside: signInInside, Write: own == ""}}
	if own != "" {
		folders = append(folders, shared.SharedFolder{Here: s.own(own), Inside: ownInside, Write: true})
	}
	var err error
	for _, folder := range folders {
		err = errors.Join(err, os.MkdirAll(folder.Here, 0o700))
	}
	return folders, err
}

func (s SignIns) own(own string) string { return filepath.Join(s.Dir, claudeSignIn+"-own", own) }

// forget deletes what is kept for own.
func (s SignIns) forget(own string) error { return os.RemoveAll(s.own(own)) }
