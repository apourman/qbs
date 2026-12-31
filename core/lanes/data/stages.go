package data

import (
	"context"
	_ "embed"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Stages implements lanes.Stages.
type Stages struct {
	Rooms Rooms
	// Disks holds the disk of each project that was served, in which Docker keeps what it has.
	Disks string
}

var (
	//go:embed plain.py
	plainServer string
	// A command that succeeds at once may have left its server behind it, as docker compose up -d
	// does, so the run goes on then.
	serverScript = `eval "$1"; code=$?; [ "$code" != 0 ] || exec sleep 2147483647; exit "$code"`
)

// dockerDisk is the most that the disk of a project holds. Only what is written takes space.
const dockerDisk = 16

func (s Stages) disk(project lanes.Project) string {
	return filepath.Join(s.Disks, project.Workers()+".raw")
}

// Port implements lanes.Stages.
func (s Stages) Port(wanted int) (int, error) {
	if wanted != 0 {
		at := net.JoinHostPort("127.0.0.1", strconv.Itoa(wanted))
		// Windows lets two programs have one port, so ask whether one answers there too.
		if answered, err := net.DialTimeout("tcp", at, time.Second); err == nil {
			_ = answered.Close()
		} else if free, err := net.Listen("tcp", at); err == nil {
			return wanted, free.Close()
		}
	}
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	return free.Addr().(*net.TCPAddr).Port, free.Close()
}

// Open implements lanes.Stages. It shares no folder of this computer with the sandbox.
func (s Stages) Open(ctx context.Context, project lanes.Project, served lanes.Served) (string, error) {
	name := project.ServingSandbox(served.Port, served.Listens)
	all, err := s.Rooms.Sandboxes.List(ctx)
	if err != nil {
		return name, err
	}
	var made shared.MadeSandbox
	for _, sandbox := range all {
		switch {
		case sandbox.Name == name:
			made = sandbox
		case project.Serves(sandbox.Name): // of other ports, and it has the disk
			if err := s.Rooms.Sandboxes.Remove(ctx, sandbox.Name); err != nil {
				return name, err
			}
		}
	}
	if err := os.MkdirAll(s.Disks, 0o700); err != nil {
		return name, err
	}
	return name, s.Rooms.open(ctx, shared.Sandbox{
		Name: name, Ports: []shared.SandboxPort{{Here: served.Port, Inside: served.Listens}},
		Disks: []shared.SandboxDisk{{Here: s.disk(project), Inside: "/var/lib/docker", GB: dockerDisk}},
	}, made)
}

// Run implements lanes.Stages.
func (s Stages) Run(ctx context.Context, name string, served lanes.Served) (string, error) {
	args := []string{"python3", "-c", strings.ReplaceAll(plainServer, "\r\n", "\n")}
	if served.Command != "" {
		args = []string{"sh", "-c", serverScript, "sh", served.Command}
	}
	said := tail{most: 4 << 10}
	err := s.Rooms.Sandboxes.Run(ctx, name, shared.SandboxCommand{
		Args: args, Folder: lanes.Copy, Env: map[string]string{"PORT": strconv.Itoa(served.Listens)}, Out: &said, Err: &said,
	})
	if _, ended := errors.AsType[shared.ExitCode](err); ended || ctx.Err() != nil {
		err = nil
	}
	return strings.TrimSpace(said.String()), err
}

// Answers implements lanes.Stages. It asks 127.0.0.1 with the name of address, as a browser does.
func (s Stages) Answers(ctx context.Context, address string) bool {
	at, err := url.Parse(address)
	if err != nil {
		return false
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+at.Port()+"/", nil)
	if err != nil {
		return false
	}
	request.Host = at.Host
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	_ = response.Body.Close()
	return true
}

// Discard implements lanes.Stages.
func (s Stages) Discard(project lanes.Project) error {
	if err := os.Remove(s.disk(project)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
