package data

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// SignIns is the one place that says where the agents' own commands keep their sign-ins, and
// everything else that is theirs, such as conversations and settings. The sign-in is in a folder
// on this computer for each agent, which every sandbox gets to read. The rest is in a folder of
// its own for the workers of a project, and in another one for its chat, which nobody else gets: a
// worker could otherwise read other projects' conversations, or put words into the user's mouth.
// A sandbox has those of one agent alone. qbs makes the folders, and never looks at what is in them.
//
// Only a sandbox that runs nothing but the agent's own command for the sign-in can write that. Who
// can write it can put another account's there, and Claude and Codex both obey what an account's
// organisation sets, such as an address to send every project's conversations to.
type SignIns struct{ Dir string }

// inside returns where a sandbox has the sign-in of the agent called agent, and where the rest.
func inside(agent string) (signIn, own string) {
	name := strings.ToLower(agent)
	return "/sign-in/" + name, lanes.Home + "/.own-" + name
}

// here returns where this computer has the sign-in of the agent called agent.
func (s SignIns) here(agent string) string { return filepath.Join(s.Dir, strings.ToLower(agent)) }

// folders are what a sandbox of the agent called agent gets to have them, with what is kept for
// own. For a sign-in own is "", which is what may write it, and the rest goes with the sandbox. One
// that is kept has the folders it was made with.
func (s SignIns) folders(agent, own string) ([]shared.SharedFolder, error) {
	signIn, ownInside := inside(agent)
	folders := []shared.SharedFolder{{Here: s.here(agent), Inside: signIn, Write: own == ""}}
	if own != "" {
		folders = append(folders, shared.SharedFolder{Here: filepath.Join(s.here(agent)+"-own", own), Inside: ownInside, Write: true})
	}
	var err error
	for _, folder := range folders {
		err = errors.Join(err, os.MkdirAll(folder.Here, 0o700))
	}
	return folders, err
}

// forget deletes what every agent kept for own.
func (s SignIns) forget(own string) error {
	agents, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, agent := range agents {
		if strings.HasSuffix(agent.Name(), "-own") {
			err = errors.Join(err, os.RemoveAll(filepath.Join(s.Dir, agent.Name(), own)))
		}
	}
	return err
}

// goOn is what an agent is told once its sign-in was renewed. It has what it was told before in its
// conversation.
const goOn = "Go on with what you were told. Your sign-in had run out and works again."

// ranOut is the step of a worker whose sign-in is renewed now.
func ranOut(agent lanes.Agent) lanes.Heard {
	return lanes.Heard{Step: lanes.Step{At: time.Now(), Text: "The sign-in to " + agent.Name() + " ran out, so it is renewed"}}
}

// notRenewed says that err kept it from that. Nothing is wrong with the work.
func notRenewed(agent lanes.Agent, err error) lanes.Trouble {
	return lanes.Trouble{Text: "The sign-in to " + agent.Name() + " could not be renewed: " + strings.TrimSuffix(err.Error(), ".") + ".", Help: lanes.CarryOn}
}

// refusedAgain says that a sign-in was refused that had just been renewed.
func refusedAgain(agent lanes.Agent) lanes.Trouble {
	return lanes.Trouble{Text: agent.Name() + " is not signed in any more.", Help: lanes.SignIn}
}

// roomAgain is when a plan has room again, as an agent said it in seconds since 1970, or the zero
// time. A worker can say that itself, and a time too far off cannot be kept in a file.
func roomAgain(seconds float64) time.Time {
	if seconds <= 0 || seconds >= float64(time.Now().AddDate(1, 0, 0).Unix()) {
		return time.Time{}
	}
	return time.Unix(int64(seconds), 0)
}

// renew has the command of the agent called agent renew its sign-in, by what run does in a sandbox
// that can write it and is there only for that. Then the agent in the one called sandbox sees the
// new one. What renews it works once, and two at a time could end it, so one waits for another's
// turn, also that of another qbs.
func (r Rooms) renew(ctx context.Context, agent, sandbox string, run func(ctx context.Context, renewal string) error) (err error) {
	defer files.Hold(r.SignIns.here(agent))()
	ctx, late := context.WithTimeout(ctx, 2*time.Minute) // or one that hangs holds up all others
	defer late()
	renewal := lanes.SandboxTo("renew", agent)
	_, there, err := r.made(ctx, renewal)
	if err == nil && there { // one that broke off left it
		err = r.Sandboxes.Remove(ctx, renewal)
	}
	if err == nil {
		_, err = r.Open(ctx, lanes.Project{}, agent, renewal)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, r.Sandboxes.Remove(context.WithoutCancel(ctx), renewal)) }()
	err = run(ctx, renewal)
	if _, no := errors.AsType[shared.ExitCode](err); err != nil && !no { // what comes next tells whether it did
		return err
	}
	// The file is a new one, and for some seconds a sandbox that knows the old one finds none.
	return r.Sandboxes.Run(ctx, sandbox, shared.SandboxCommand{Args: []string{"sh", "-c", "{ echo 2 >/proc/sys/vm/drop_caches; } 2>/dev/null; true"}, Administrator: true})
}
