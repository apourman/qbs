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
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Rooms implements lanes.Rooms.
type Rooms struct {
	Sandboxes shared.Sandboxes
	SignIns   SignIns
	// Size is what the user chose for sandboxes.
	Size  func() (shared.SandboxSize, error)
	Notes Notes
	Kit   Kit
}

// Open implements lanes.Rooms. A sandbox keeps the folders it was made with, so when others are
// wanted, such as after the notes were moved, a new one takes its place.
func (r Rooms) Open(ctx context.Context, project lanes.Project, agent, name string) (lanes.Given, error) {
	if project == (lanes.Project{}) { // for a sign-in
		folders, err := r.SignIns.folders(agent, "")
		if err != nil {
			return lanes.Given{}, err
		}
		return lanes.Given{}, r.open(ctx, shared.Sandbox{Name: name, Size: booth, Folders: folders}, shared.MadeSandbox{})
	}
	folders, err := r.SignIns.folders(agent, project.Workers())
	if err != nil {
		return lanes.Given{}, err
	}
	made, there, err := r.made(ctx, name)
	if err != nil {
		return lanes.Given{}, err
	}
	if err := r.Notes.settle(name, made.Folders); err != nil { // of a qbs that ended before it did
		return lanes.Given{}, err
	}
	notes, given, err := r.Notes.folders(project, name)
	if err != nil {
		return given, err
	}
	kit, lacks, err := r.Kit.lay()
	if err != nil {
		return given, fmt.Errorf("get the skills and instructions ready: %w", err)
	}
	if lacks != "" {
		given.Lacks = append(given.Lacks, lacks)
	}
	sandbox := shared.Sandbox{Name: name, Folders: append(append(folders, notes...), kit)}
	if there && !same(made.Folders, sandbox.Folders) {
		if err := r.Sandboxes.Remove(ctx, name); err != nil {
			return given, err
		}
		made = shared.MadeSandbox{}
	}
	if err := r.open(ctx, sandbox, made); err != nil {
		return given, err
	}
	go r.Notes.watch(ctx, notes)
	return given, r.script(ctx, name, inScript, nil, nil, lanes.Notes, lanes.Copy, lanes.Desk)
}

// same reports whether both have the same folders in the same places.
func same(made, wanted []shared.SharedFolder) bool {
	return len(made) == len(wanted) && !slices.ContainsFunc(wanted, func(folder shared.SharedFolder) bool {
		if real, err := files.RealPath(folder.Here); err == nil {
			folder.Here = real // as the sandbox was given it
		}
		return !slices.Contains(made, folder)
	})
}

// made returns the sandbox called name, and whether there is one.
func (r Rooms) made(ctx context.Context, name string) (shared.MadeSandbox, bool, error) {
	all, err := r.Sandboxes.List(ctx)
	for _, sandbox := range all {
		if sandbox.Name == name {
			return sandbox, true, err
		}
	}
	return shared.MadeSandbox{}, false, err
}

// open starts the sandbox. When there is one of its name, that is made, and otherwise it is made as given.
func (r Rooms) open(ctx context.Context, sandbox shared.Sandbox, made shared.MadeSandbox) error {
	name := sandbox.Name
	if made.Running {
		return nil
	}
	if made.Name != "" {
		err := r.Sandboxes.Resume(ctx, name)
		if _, full := errors.AsType[shared.NoRoom](err); err != nil && !full && ctx.Err() == nil {
			return lanes.Trouble{Text: "Its sandbox does not start any more: " + err.Error() + ". Clear it on the project's page. The next worker then gets a new one."}
		}
		return err
	}
	err := r.Sandboxes.Start(ctx, sandbox)
	if errors.Is(err, shared.ErrNotSetUp) {
		return lanes.Trouble{Text: "Sandboxes are not ready on this computer yet.", Help: lanes.SetUp}
	}
	return err
}

var (
	//go:embed in.sh
	inScript string
	//go:embed desk.sh
	deskScript string
	//go:embed put.sh
	putScript string
	//go:embed take.sh
	takeScript string
	//go:embed put_large.sh
	putLargeScript string
	//go:embed take_large.sh
	takeLargeScript string
	//go:embed watch.sh
	watchScript string
	//go:embed end.sh
	endScript string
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

// question is what a line of desk.sh is: a name for the question, and the question.
var question = regexp.MustCompile(`^([a-zA-Z0-9]{1,40}) (.*)$`)

// Answer implements lanes.Rooms.
func (r Rooms) Answer(ctx context.Context, name string, answer func(asked []byte) []byte) {
	for ctx.Err() == nil { // it goes on when somebody in the sandbox ends the script
		_ = r.script(ctx, name, deskScript, nil, &lines{each: func(line []byte) {
			if parts := question.FindSubmatch(line); parts != nil && ctx.Err() == nil {
				_ = r.script(ctx, name, `cat >"$1/$2.new" && mv "$1/$2.new" "$1/$2.answer"`, bytes.NewReader(answer(parts[2])), nil, lanes.Desk, string(parts[1]))
			}
		}}, lanes.Desk)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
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

// PutLarge implements lanes.Rooms.
func (r Rooms) PutLarge(ctx context.Context, name string, archive io.Reader) error {
	if err := r.script(ctx, name, putLargeScript, archive, nil); err != nil {
		return fmt.Errorf("the project's large files could not be copied into the sandbox: %w", err)
	}
	return nil
}

// TakeLarge implements lanes.Rooms.
func (r Rooms) TakeLarge(ctx context.Context, name string, files []lanes.LargeFile, archive io.Writer) error {
	var names strings.Builder
	for _, file := range files {
		names.WriteString(file.At() + "\n")
	}
	if err := r.script(ctx, name, takeLargeScript, strings.NewReader(names.String()), archive); err != nil {
		return fmt.Errorf("the large files that the worker made could not be saved: %w", err)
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
	// Question is what it waits to have answered.
	Question texts `json:"question"`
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
	if json.Unmarshal(out.Bytes(), &there) != nil || json.Unmarshal(out.Bytes(), &report) != nil || there["left"] == nil && len(report.Question) == 0 {
		return lanes.Report{}, false, nil
	}
	if there["left"] == nil {
		// One that only asks says nothing of what was checked.
		report.Left = []string{"Everything it changed: it asked a question and did not say what it built, tested or ran."}
	}
	return lanes.Report{
		Summary: string(report.Summary), Checked: report.Checked, Left: report.Left, Look: report.Look, Limits: report.Limits, Missing: string(report.Missing), Question: strings.Join(report.Question, " "),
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

// agentMark is in the environment of an agent that is at work in the sandbox called name, and so of
// all that it runs.
func agentMark(name string) (key, value string) { return "QBS_AGENT", name }

// EndCommands implements lanes.Rooms.
func (r Rooms) EndCommands(ctx context.Context, name string) (ended int, err error) {
	var out bytes.Buffer
	key, value := agentMark(name)
	if err := r.script(ctx, name, endScript, nil, &out, key+"="+value); err != nil {
		return 0, fmt.Errorf("the command could not be ended: %w", err)
	}
	return len(bytes.Fields(out.Bytes())), nil
}

// Again implements lanes.Rooms. The notes are not settled in between: what runs in the sandbox next
// can write them, so only the Close after it may.
func (r Rooms) Again(ctx context.Context, name string) error {
	if _, err := r.stop(ctx, name); err != nil {
		return err
	}
	// Close looks through the notes only while there is this folder.
	if err := os.MkdirAll(filepath.Join(r.Notes.Spare, name), 0o700); err != nil {
		return err
	}
	return r.Sandboxes.Resume(ctx, name)
}

// Close implements lanes.Rooms.
func (r Rooms) Close(ctx context.Context, name string) error {
	made, err := r.stop(ctx, name)
	if err != nil {
		return err
	}
	return r.Notes.settle(name, made.Folders)
}

// stop ends what runs in the sandbox called name, if it does, and returns it.
func (r Rooms) stop(ctx context.Context, name string) (shared.MadeSandbox, error) {
	made, _, err := r.made(ctx, name)
	if err != nil {
		return made, err
	}
	if made.Running {
		if size, err := r.Size(); err == nil {
			// Otherwise one that grew would need room for all of that to start again.
			_ = r.Sandboxes.Resize(ctx, name, size.Memory, 0)
		}
		if err := r.Sandboxes.Stop(ctx, name); err != nil {
			return made, err
		}
	}
	return made, nil
}

// Remove implements lanes.Rooms.
func (r Rooms) Remove(ctx context.Context, name string) error {
	made, there, err := r.made(ctx, name)
	if err != nil || !there {
		return err
	}
	if err := r.Sandboxes.Remove(ctx, name); err != nil {
		return err
	}
	return r.Notes.settle(name, made.Folders)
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
