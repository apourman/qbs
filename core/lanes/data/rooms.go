package data

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Rooms implements lanes.Rooms.
type Rooms struct {
	Sandboxes shared.Sandboxes
	SignIns   SignIns
	// Size is what the user chose for sandboxes.
	Size func() (shared.SandboxSize, error)
}

// Open implements lanes.Rooms.
func (r Rooms) Open(ctx context.Context, project lanes.Project, name string) error {
	own := ""
	if project != (lanes.Project{}) {
		own = project.Workers()
	}
	folders, err := r.SignIns.folders(own)
	if err != nil {
		return err
	}
	return r.open(ctx, shared.Sandbox{Name: name, Folders: folders})
}

// open starts the sandbox, and makes it as given if there is none of its name.
func (r Rooms) open(ctx context.Context, sandbox shared.Sandbox) error {
	kept, err := r.Kept(ctx)
	if err != nil {
		return err
	}
	name := sandbox.Name
	running, there := kept[name]
	if running {
		return nil
	}
	if there {
		err := r.Sandboxes.Resume(ctx, name)
		if _, full := errors.AsType[shared.NoRoom](err); err != nil && !full && ctx.Err() == nil {
			return lanes.Trouble{Text: "Its sandbox does not start any more: " + err.Error() + ". Clear it on the project's page. The next worker then gets a new one."}
		}
		return err
	}
	err = r.Sandboxes.Start(ctx, sandbox)
	if errors.Is(err, shared.ErrNotSetUp) {
		return lanes.Trouble{Text: "Sandboxes are not ready on this computer yet.", Help: lanes.SetUp}
	}
	return err
}

var (
	//go:embed put.sh
	putScript string
	//go:embed take.sh
	takeScript string
	//go:embed watch.sh
	watchScript string
)

// script runs text in the home folder of the sandbox called name. Git on Windows may write the
// lines of the scripts with a carriage return, which sh does not take.
func (r Rooms) script(ctx context.Context, name, text string, in io.Reader, out io.Writer, args ...string) error {
	var problem tail
	err := r.Sandboxes.Run(ctx, name, shared.SandboxCommand{
		Args: append([]string{"sh", "-c", strings.ReplaceAll(text, "\r\n", "\n"), "sh"}, args...), Folder: lanes.Home, In: in, Out: out, Err: &problem,
	})
	if _, ended := errors.AsType[shared.ExitCode](err); ended {
		return errors.New(lanes.Cut(strings.TrimSpace(problem.String()), 400))
	}
	return err
}

// Put implements lanes.Rooms.
func (r Rooms) Put(ctx context.Context, name string, bundle io.Reader) error {
	if err := r.script(ctx, name, putScript, bundle, nil); err != nil {
		return fmt.Errorf("the project could not be copied into the sandbox: %w", err)
	}
	return nil
}

// Take implements lanes.Rooms.
func (r Rooms) Take(ctx context.Context, name, base string, bundle io.Writer) error {
	if err := r.script(ctx, name, takeScript, nil, bundle, base); err != nil {
		return fmt.Errorf("what the worker made could not be saved: %w", err)
	}
	return nil
}

// reported is the report as the agent writes it, which may have one text for a list.
type reported struct {
	Summary text  `json:"summary"`
	Checked texts `json:"checked"`
	Left    texts `json:"left"`
	Look    texts `json:"look"`
	Limits  texts `json:"limits"`
	Missing text  `json:"missing"`
}

const (
	mostTexts   = 40
	longestText = 1000
	longReport  = 256 << 10
)

type text string

func (t *text) UnmarshalJSON(data []byte) error {
	var said string
	if string(data) == "null" {
		return nil
	}
	err := json.Unmarshal(data, &said)
	*t = text(lanes.Cut(strings.TrimSpace(said), 4*longestText))
	return err
}

type texts []string

func (t *texts) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		var one string
		if json.Unmarshal(data, &one) != nil {
			return err
		}
		list = []string{one}
	}
	for _, one := range list {
		if one = lanes.Cut(strings.TrimSpace(one), longestText); one != "" && len(*t) < mostTexts {
			*t = append(*t, one)
		}
	}
	return nil
}

// Report implements lanes.Rooms. One that cannot be read counts as none, since what it says
// about what was not checked is then not known.
func (r Rooms) Report(ctx context.Context, name string) (lanes.Report, bool, error) {
	var out bytes.Buffer
	if err := r.script(ctx, name, `[ ! -f "$1" ] || head -c "$2" "$1"`, nil, &out, lanes.Reported, fmt.Sprint(longReport)); err != nil {
		return lanes.Report{}, false, err
	}
	// Without the list of what is left, nobody knows that it is empty.
	var there map[string]json.RawMessage
	var report reported
	if json.Unmarshal(out.Bytes(), &there) != nil || there["left"] == nil || json.Unmarshal(out.Bytes(), &report) != nil {
		return lanes.Report{}, false, nil
	}
	return lanes.Report{
		Summary: string(report.Summary), Checked: report.Checked, Left: report.Left, Look: report.Look, Limits: report.Limits, Missing: string(report.Missing),
	}, true, nil
}

// Try implements lanes.Rooms.
func (r Rooms) Try(ctx context.Context, name, command string) (string, int, error) {
	said := tail{most: 24 << 10}
	err := r.Sandboxes.Run(ctx, name, shared.SandboxCommand{Args: []string{"sh", "-c", command}, Folder: lanes.Copy, Out: &said, Err: &said})
	code, ended := errors.AsType[shared.ExitCode](err)
	if ended {
		err = nil
	}
	return said.String(), int(code), err
}

// Watch implements lanes.Rooms.
func (r Rooms) Watch(ctx context.Context, name string, tell func(lanes.Space)) {
	size, err := r.Size()
	if err != nil {
		return // what was chosen cannot be read, which starting a sandbox says
	}
	_ = r.script(ctx, name, watchScript, nil, &lines{each: func(line []byte) {
		space := lanes.Space{MostMemory: size.MostMemory}
		if n, _ := fmt.Sscan(string(line), &space.Disk, &space.DiskFree, &space.Memory, &space.MemoryFree); n == 4 {
			tell(space)
		}
	}})
}

// Grow implements lanes.Rooms.
func (r Rooms) Grow(ctx context.Context, name string, size shared.SandboxSize) error {
	return r.Sandboxes.Resize(ctx, name, size.Memory, size.Disk)
}

// Close implements lanes.Rooms.
func (r Rooms) Close(ctx context.Context, name string) error {
	if kept, err := r.Kept(ctx); err != nil || !kept[name] {
		return err
	}
	if size, err := r.Size(); err == nil {
		// Otherwise one that grew would need room for all of that to start again.
		_ = r.Sandboxes.Resize(ctx, name, size.Memory, 0)
	}
	return r.Sandboxes.Stop(ctx, name)
}

// Remove implements lanes.Rooms.
func (r Rooms) Remove(ctx context.Context, name string) error {
	kept, err := r.Kept(ctx)
	if _, there := kept[name]; err != nil || !there {
		return err
	}
	return r.Sandboxes.Remove(ctx, name)
}

// Forget implements lanes.Rooms.
func (r Rooms) Forget(project lanes.Project) error { return r.SignIns.forget(project.Workers()) }

// Kept implements lanes.Rooms.
func (r Rooms) Kept(ctx context.Context) (map[string]bool, error) {
	made, err := r.Sandboxes.List(ctx)
	kept := map[string]bool{}
	for _, sandbox := range made {
		kept[sandbox.Name] = sandbox.Running
	}
	return kept, err
}

// longest is how long a line of a sandbox may be. The rest of a longer one is left out.
const longest = 16 << 20

// lines calls each with every whole line that is written to it.
type lines struct {
	each func([]byte)
	rest []byte
}

func (l *lines) Write(data []byte) (int, error) {
	size := len(data)
	for {
		line, after, whole := bytes.Cut(data, []byte("\n"))
		if len(l.rest)+len(line) <= longest {
			l.rest = append(l.rest, line...)
		}
		if !whole {
			return size, nil
		}
		l.each(l.rest)
		l.rest, data = l.rest[:0], after
	}
}

// tail keeps the end of what is written to it, 4 KB unless most says another size. Exec writes
// Out and Err one after the other when both are the same.
type tail struct {
	most int
	kept []byte
}

func (t *tail) Write(data []byte) (int, error) {
	t.kept = append(t.kept, data...)
	t.kept = t.kept[max(0, len(t.kept)-cmp.Or(t.most, 4096)):]
	return len(data), nil
}

func (t *tail) String() string { return strings.ToValidUTF8(string(t.kept), "") }
