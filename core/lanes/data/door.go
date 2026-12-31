package data

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"strings"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

var (
	//go:embed door.sh
	doorScript string
	//go:embed let-in.sh
	letInScript string
)

// signInBrowser is the one that an agent's command finds in a sandbox of OpenToSignIn.
const signInBrowser = lanes.Home + "/.sign-in-browser"

// signInPorts is how many ports that sandbox has. The command waits for its maker's answer at any
// that is free, so there are no others, and whatever else goes on there needs some too.
const signInPorts = 16

// OpenToSignIn implements lanes.Rooms.
func (r Rooms) OpenToSignIn(ctx context.Context, name string) error {
	folders, err := r.SignIns.folders("")
	if err != nil {
		return err
	}
	first, err := freePorts(signInPorts)
	if err != nil {
		return err
	}
	sandbox := shared.Sandbox{Name: name, Size: booth, Folders: folders}
	for port := first; port < first+signInPorts; port++ {
		sandbox.Ports = append(sandbox.Ports, shared.SandboxPort{Here: port, Inside: port})
	}
	if err := r.open(ctx, sandbox, shared.MadeSandbox{}); err != nil {
		return err
	}
	return r.script(ctx, name, doorScript, nil, nil, fmt.Sprint(first), fmt.Sprint(first+signInPorts-1), signInBrowser)
}

// freePorts returns the first of n ports in a row that nobody on this computer listens with. They
// are below those that systems give to whoever asks for any.
func freePorts(n int) (int, error) {
	for range 100 {
		if first := 20000 + rand.IntN(10000); nobodyAt(first, n) {
			return first, nil
		}
	}
	return 0, errors.New("this computer has no ports free to sign in with")
}

func nobodyAt(first, n int) bool {
	for port := first; port < first+n; port++ {
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			return false
		}
		defer listener.Close()
	}
	return true
}

// letIn shows the address that a command in the sandbox opens in its browser, and has the user's
// own browser reach that command, until ctx ends. The answer goes there through the sandbox's
// port, so this program never has it.
func (r Rooms) letIn(ctx context.Context, name string, show func(link string)) error {
	return r.script(ctx, name, letInScript, nil, &lines{each: func(line []byte) {
		if link := strings.TrimSpace(string(line)); strings.HasPrefix(link, "https://") {
			show(link)
		}
	}}, signInBrowser)
}
