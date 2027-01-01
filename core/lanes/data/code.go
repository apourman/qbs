package data

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// Code implements lanes.Code with the user's Git.
//
// What workers make goes into a repository of qbs's own for each project, made.git. It has no
// files checked out and knows no setting of the user's or of a worker's, so nothing in it can
// run. Everything is compared and merged there. The project itself gets one finished commit.
//
// A project may have hooks or filters that are files of the project, which a worker can have
// changed. So Git runs none of them when qbs uses it there.
type Code struct {
	Folder *Folder
	Server lanes.CodeServer
	// one brings one piece of work in at a time.
	one sync.Mutex
	// making lets one worker at a time make made.git, or the next would find half of it.
	making sync.Mutex
}

// anything is as many bytes as a worker may send back.
const anything = 4 << 30

// git runs Git in dir and returns what it prints.
func git(ctx context.Context, dir string, env []string, in io.Reader, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var out bytes.Buffer
	err := gitTo(ctx, dir, env, in, &out, args...)
	return strings.TrimSpace(out.String()), err
}

func gitTo(ctx context.Context, dir string, env []string, in io.Reader, out io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Env = dir, append(append(shared.GitEnvironForServers(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "LC_ALL=C"), env...)
	cmd.WaitDelay = time.Second
	var problem bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &problem
	err := cmd.Run()
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("the program git is not installed on this computer")
	case ctx.Err() != nil:
		return fmt.Errorf("git did not finish: %w", ctx.Err())
	case err != nil:
		return gitError{strings.TrimSpace(problem.String()), err}
	}
	return nil
}

// gitError is an error in Git's own words.
type gitError struct {
	words string
	error
}

func (e gitError) Error() string { return cmp.Or(e.words, "git: "+e.error.Error()) }
func (e gitError) Unwrap() error { return e.error }

func code(err error) int {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}
	return -1
}

// alone keeps every setting out that is not in the repository itself.
var alone = []string{
	"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_COUNT=0", "GIT_CONFIG_PARAMETERS=", "GIT_DEFAULT_HASH=sha1", "GIT_DEFAULT_REF_FORMAT=files",
	"GIT_AUTHOR_NAME=qbs", "GIT_AUTHOR_EMAIL=qbs@localhost", "GIT_COMMITTER_NAME=qbs", "GIT_COMMITTER_EMAIL=qbs@localhost",
}

func (c *Code) made(project lanes.Project) string {
	return filepath.Join(c.Folder.of(project), "made.git")
}

// in runs Git on made.git.
func (c *Code) in(ctx context.Context, project lanes.Project, in io.Reader, args ...string) (string, error) {
	return git(ctx, "", alone, in, append([]string{"--git-dir", c.made(project), "--literal-pathspecs", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...)...)
}

// at runs Git in the project, or in a worktree of it. Only Server goes to a server.
func (c *Code) at(ctx context.Context, dir string, args ...string) (string, error) {
	return c.with(ctx, shared.NoServer, dir, args...)
}

// with is at with env.
func (c *Code) with(ctx context.Context, env []string, dir string, args ...string) (string, error) {
	// Since 2.54 Git runs hooks that stand in its settings too, wherever core.hooksPath leads.
	hooks, err := shared.Off(ctx, dir, `^hook\..*\.event$`, "enabled=false")
	if err != nil {
		return "", err
	}
	return git(ctx, dir, env, nil, slices.Concat(shared.Still, hooks, args)...)
}

// staging is the name of the branch that finished work goes to, where a project has it.
const staging = "next"

// Newest implements lanes.Code.
func (c *Code) Newest(ctx context.Context, project lanes.Project) (lanes.Start, string, error) {
	return c.start(ctx, project, true)
}

// Outline implements lanes.Code.
func (c *Code) Outline(ctx context.Context, project lanes.Project) (lanes.Outline, error) {
	start, _, err := c.start(ctx, project, false)
	if err != nil || start.Commit == "" {
		return lanes.Outline{}, err
	}
	files, err := c.at(ctx, project.Code, "ls-tree", "-r", "--name-only", "-z", start.Commit)
	if err != nil {
		return lanes.Outline{}, err
	}
	latest, err := c.at(ctx, project.Code, "log", "-10", "--no-show-signature", "--format=%cs %s", start.Commit)
	return lanes.Outline{Branch: start.Branch, Files: strings.FieldsFunc(files, func(r rune) bool { return r == 0 }), Latest: strings.Split(latest, "\n")}, err
}

// start finds the commit that the next worker starts from. ask says to ask the code server first.
func (c *Code) start(ctx context.Context, project lanes.Project, ask bool) (lanes.Start, string, error) {
	if inside, err := c.at(ctx, project.Code, "rev-parse", "--show-prefix"); err != nil || inside != "" {
		if err != nil && code(err) != 128 {
			return lanes.Start{}, "", err
		}
		return lanes.Start{}, "The project's code is not in a Git repository of its own, so qbs could not tell what a worker changed.", nil
	}
	has := func(ref string) (string, bool) {
		commit, err := c.at(ctx, project.Code, "rev-parse", "--quiet", "--verify", "--end-of-options", ref+"^{commit}")
		return commit, err == nil
	}
	start := lanes.Start{}
	// ponytail: the code server is the remote that is called origin, as Git and qbs name it.
	if _, err := c.at(ctx, project.Code, "config", "--get", "remote.origin.url"); err == nil && ask {
		asking, enough := context.WithTimeout(ctx, 2*time.Minute)
		err := c.Server.Fetch(asking, project.Code)
		enough()
		if ctx.Err() != nil {
			return start, "", ctx.Err()
		}
		if err != nil {
			start.Behind = "The project's code server did not answer, so this starts from what this computer knew of it."
		}
	}
	names := []string{staging}
	if head, err := c.at(ctx, project.Code, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		names = append(names, strings.TrimPrefix(head, "origin/"))
	}
	names = append(names, "main", "master")
	if head, err := c.at(ctx, project.Code, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		names = append(names, head)
	}
	for _, name := range names {
		here, isHere := has("refs/heads/" + name)
		there, isThere := has("refs/remotes/origin/" + name)
		if !isHere && !isThere {
			continue
		}
		start.Branch = name
		if start.Choose(here, there,
			func(commit, earlier string) bool { return c.holds(ctx, project, commit, earlier) },
			func(earlier, commit string) bool { return c.broughtIn(ctx, project, earlier, commit) },
		) {
			return lanes.Start{}, fmt.Sprintf("The branch %s on this computer and the one on the code server have each changed. Join them first, for example with git pull in the project's folder.", name), nil
		}
		return start, "", nil
	}
	return lanes.Start{}, "The project has no history yet. Save its files in Git once, then a worker can start from them.", nil
}

// holds reports whether the history of commit has earlier in it.
func (c *Code) holds(ctx context.Context, project lanes.Project, commit, earlier string) bool {
	_, err := c.at(ctx, project.Code, "merge-base", "--is-ancestor", earlier, commit)
	return err == nil
}

// broughtIn reports whether the history of commit has, after earlier, work of a worker that
// was brought in.
func (c *Code) broughtIn(ctx context.Context, project lanes.Project, earlier, commit string) bool {
	found, err := c.at(ctx, project.Code, "rev-list", "-1", "--fixed-strings", "--grep="+lanes.ByWorker, earlier+".."+commit)
	return err == nil && found != ""
}

// make makes made.git unless it is there.
func (c *Code) make(ctx context.Context, project lanes.Project) error {
	c.making.Lock()
	defer c.making.Unlock()
	if _, err := os.Stat(filepath.Join(c.made(project), "HEAD")); err == nil {
		return nil
	}
	if err := os.MkdirAll(c.Folder.of(project), 0o700); err != nil {
		return err
	}
	_, err := c.in(ctx, project, nil, "init", "--quiet", "--bare", "--template=")
	return err
}

// keepStart copies commit with its history into made.git, where a ref then holds it.
func (c *Code) keepStart(ctx context.Context, project lanes.Project, commit string) error {
	if err := c.make(ctx, project); err != nil {
		return err
	}
	if _, err := c.in(ctx, project, nil, "cat-file", "-e", commit+"^{commit}"); err != nil {
		// Only a ref can be fetched for sure, so the project's own Git sends it.
		if err := c.index(ctx, project, func(pack io.Writer) error {
			return c.Server.Pack(ctx, project.Code, commit, pack)
		}); err != nil {
			return fmt.Errorf("qbs could not copy the project's history: %w", err)
		}
	}
	_, err := c.in(ctx, project, nil, "update-ref", "refs/qbs/from/"+commit, commit)
	return err
}

// packed is the command that writes the objects of the commits it reads.
var packed = []string{"pack-objects", "--quiet", "--stdout", "--revs", "--delta-base-offset"}

// index has the Git of made.git take the objects that pack writes.
func (c *Code) index(ctx context.Context, project lanes.Project, pack func(io.Writer) error, args ...string) error {
	reader, writer := io.Pipe()
	go func() { writer.CloseWithError(pack(writer)) }()
	_, err := c.in(ctx, project, reader, append([]string{"index-pack", "--stdin"}, args...)...)
	reader.CloseWithError(io.ErrClosedPipe)
	return err
}

// check has Git look at all that made adds to base as it does at what a stranger sends. It
// refuses names that lead out of the project or into .git, for example.
func (c *Code) check(ctx context.Context, project lanes.Project, base, made string) error {
	// What it reads is in made.git already, so it writes that to a folder that goes again.
	dir, err := os.MkdirTemp(c.Folder.of(project), "checked-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	return c.index(ctx, project, func(pack io.Writer) error {
		return gitTo(ctx, "", alone, strings.NewReader(made+"\n^"+base+"\n"), pack, append([]string{"--git-dir", c.made(project)}, packed...)...)
	}, "--strict", filepath.Join(dir, "made.pack"))
}

// Pack implements lanes.Code.
func (c *Code) Pack(ctx context.Context, project lanes.Project, commit string, bundle io.Writer) error {
	if err := c.keepStart(ctx, project, commit); err != nil {
		return err
	}
	// ponytail: the whole history goes in each time. A sandbox that is kept has most of it.
	return gitTo(ctx, "", alone, nil, bundle, "--git-dir", c.made(project), "bundle", "create", "--quiet", "-", "refs/qbs/from/"+commit)
}

// bundleHead is the first line of a bundle.
const bundleHead = "# v2 git bundle\n"

// Keep implements lanes.Code.
func (c *Code) Keep(ctx context.Context, project lanes.Project, worker, base string, bundle io.Reader) (string, []lanes.Change, error) {
	file, err := os.CreateTemp(c.Folder.of(project), "made-")
	if err != nil {
		return "", nil, err
	}
	defer os.Remove(file.Name())
	// Git would take another file for a pointer to a repository, and follow it anywhere.
	sent := bufio.NewReader(bundle)
	if head, _ := sent.Peek(len(bundleHead)); len(head) > 0 && string(head) != bundleHead && string(head) != "# v3 git bundle\n" {
		_ = file.Close()
		return "", nil, errors.New("qbs does not take what the worker made: it is not a Git bundle")
	}
	size, err := io.Copy(file, io.LimitReader(sent, anything+1))
	if err = errors.Join(err, file.Close()); err != nil || size == 0 {
		return "", nil, err
	}
	if size > anything {
		return "", nil, errors.New("the worker made more than 4 GB, which qbs does not take")
	}
	// Newer versions of Git check what is in the bundle here. Older ones, 2.43 too, do not
	// for a bundle, so check does below.
	came := "refs/qbs/came/" + worker
	if _, err := c.in(ctx, project, nil, "-c", "fetch.fsckObjects=true", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--force", file.Name(), "refs/qbs/made:"+came); err != nil {
		return "", nil, fmt.Errorf("qbs does not take what the worker made: %w", err)
	}
	was, err := c.in(ctx, project, nil, "rev-parse", base+"^{tree}")
	if err != nil {
		return "", nil, err
	}
	is, err := c.in(ctx, project, nil, "rev-parse", came+"^{tree}")
	if err != nil || is == was {
		return "", nil, err
	}
	// One commit of qbs's own, whatever history the worker sent.
	made, err := c.in(ctx, project, strings.NewReader("A worker's work"), "commit-tree", is, "-p", base)
	if err != nil {
		return "", nil, err
	}
	if err := c.check(ctx, project, base, made); err != nil {
		_, forgot := c.in(ctx, project, nil, "update-ref", "-d", came)
		return "", nil, errors.Join(fmt.Errorf("qbs does not take what the worker made: %w", err), forgot)
	}
	if _, err := c.in(ctx, project, nil, "update-ref", "refs/qbs/made/"+worker, made); err != nil {
		return "", nil, err
	}
	changes, err := c.changes(ctx, project, base, made)
	if err != nil {
		return made, changes, err
	}
	hooks, err := c.hooks(ctx, project)
	if hooks != "" {
		lanes.HooksIn(changes, hooks)
	}
	return made, changes, err
}

// hooks returns the folder in the project, from its top, that its Git takes hooks from, or "".
// Not through at, which has Git take them from nowhere.
func (c *Code) hooks(ctx context.Context, project lanes.Project) (string, error) {
	folder, err := git(ctx, project.Code, nil, nil, "config", "--type=path", "--get", "core.hooksPath")
	if code(err) == 1 { // it is not set
		return "", nil
	}
	if err != nil || folder == "" {
		return "", err
	}
	if filepath.IsAbs(folder) {
		if folder, err = filepath.Rel(project.Code, folder); err != nil {
			return "", nil // on another drive
		}
	}
	if folder = path.Clean(filepath.ToSlash(folder)); !filepath.IsLocal(folder) || folder == "." {
		return "", nil
	}
	return folder, nil
}

var kinds = map[string]lanes.ChangeKind{"A": lanes.Added, "D": lanes.Deleted}

func (c *Code) changes(ctx context.Context, project lanes.Project, from, to string) ([]lanes.Change, error) {
	compare := func(how string) ([]string, error) {
		out, err := c.in(ctx, project, nil, "diff", "--no-ext-diff", "--no-textconv", "--no-renames", how, "-z", from, to)
		return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), err
	}
	names, err := compare("--name-status")
	if err != nil {
		return nil, err
	}
	counts, err := compare("--numstat")
	if err != nil {
		return nil, err
	}
	lineCounts := map[string][2]int{}
	for _, count := range counts {
		if fields := strings.SplitN(count, "\t", 3); len(fields) == 3 {
			added, _ := strconv.Atoi(fields[0]) // a file without lines has a -
			removed, _ := strconv.Atoi(fields[1])
			lineCounts[fields[2]] = [2]int{added, removed}
		}
	}
	var changes []lanes.Change
	for i := 0; i+1 < len(names); i += 2 {
		path := names[i+1]
		changes = append(changes, lanes.Change{Path: path, Kind: cmp.Or(kinds[names[i]], lanes.Changed), Added: lineCounts[path][0], Removed: lineCounts[path][1]})
	}
	return changes, nil
}

// longestDifference is as much as a page shows of one file.
const longestDifference = 200 << 10

// Difference implements lanes.Code.
func (c *Code) Difference(ctx context.Context, project lanes.Project, w lanes.Worker, path string) (string, error) {
	out, err := c.in(ctx, project, nil, "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-color", w.From.Commit, w.Made, "--", path)
	if len(out) > longestDifference {
		out = out[:strings.LastIndex(out[:longestDifference], "\n")+1] + "… and more. Make a copy to see all of it."
	}
	return strings.ToValidUTF8(out, "�"), err
}

// BringIn implements lanes.Code.
func (c *Code) BringIn(ctx context.Context, project lanes.Project, w lanes.Worker) (lanes.Merged, error) {
	c.one.Lock()
	defer c.one.Unlock()
	now, refusal, err := c.Newest(ctx, project)
	if err != nil || refusal != "" {
		return lanes.Merged{Refusal: refusal}, err
	}
	// The work goes on top of what only this computer has, also where it did not start from that.
	if here, err := c.at(ctx, project.Code, "rev-parse", "--quiet", "--verify", "refs/heads/"+now.Branch); err == nil && c.holds(ctx, project, here, now.Commit) {
		now.Commit = here
	}
	if err := c.keepStart(ctx, project, now.Commit); err != nil {
		return lanes.Merged{}, err
	}
	tree := ""
	if now.Commit == w.From.Commit {
		tree, err = c.in(ctx, project, nil, "rev-parse", w.Made+"^{tree}")
	} else {
		tree, err = c.in(ctx, project, nil, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", now.Commit, w.Made)
		if code(err) == 1 {
			_, files, _ := strings.Cut(tree, "\x00")
			return lanes.Merged{Clash: strings.FieldsFunc(files, func(r rune) bool { return r == 0 })}, nil
		}
		if code(err) == 128 || code(err) == 129 {
			err = fmt.Errorf("Git could not join the work with what is new in the project, which takes Git 2.38 or later: %w", err)
		}
		tree = strings.Trim(tree, "\x00")
	}
	if err != nil {
		return lanes.Merged{}, err
	}
	if refusal, err := c.points(ctx, project, now.Commit, tree); err != nil || refusal != "" {
		return lanes.Merged{Refusal: refusal}, err
	}
	large, refusal, err := c.lay(ctx, project, now.Commit, tree)
	if err != nil || refusal != "" {
		return lanes.Merged{Refusal: refusal}, err
	}
	env := alone
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		// It is the user who brings it in. Without a name of theirs it is qbs.
		if name, email, ok := c.person(ctx, project, who); ok {
			env = append(slices.Clone(env), "GIT_"+who+"_NAME="+name, "GIT_"+who+"_EMAIL="+email)
		}
	}
	commit, err := git(ctx, "", env, strings.NewReader(w.Message()), "--git-dir", c.made(project), "commit-tree", tree, "-p", now.Commit)
	if err != nil {
		return lanes.Merged{}, err
	}
	const ready = "refs/qbs/ready"
	if _, err := c.in(ctx, project, nil, "update-ref", ready, commit); err != nil {
		return lanes.Merged{}, err
	}
	// That is on this computer.
	near := []string{"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=file"}
	if _, err := c.with(ctx, near, project.Code, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules", c.made(project), ready); err != nil {
		return lanes.Merged{}, err
	}
	merged, err := c.move(ctx, project, now.Branch, commit)
	if merged.Brought.Commit != "" {
		merged.Brought.Large = len(large)
		c.drop(project, large)
	}
	return merged, err
}

// points says why what tree changes in from is not brought in, or "".
func (c *Code) points(ctx context.Context, project lanes.Project, from, tree string) (string, error) {
	out, err := c.in(ctx, project, nil, "diff-tree", "-r", "--no-renames", "-z", from, tree)
	if err != nil {
		return "", err
	}
	led, err := c.led(ctx, project, from)
	if err != nil {
		return "", err
	}
	// Each change is a line that starts with the modes before and after, then its path.
	fields := strings.Split(out, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		if refusal := lanes.ServerRefusal(fields[i+1]); refusal != "" {
			return refusal, nil
		}
		modes := strings.Fields(fields[i])
		if len(modes) < 2 || modes[1] == "000000" { // it takes the path away
			continue
		}
		if refusal := lanes.PointerRefusal(fields[i+1], modes[1] == "120000", led); refusal != "" {
			return refusal, nil
		}
	}
	list, err := c.at(ctx, project.Code, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return "", err
	}
	var folders []string
	for field := range strings.SplitSeq(list, "\x00") {
		if folder, ok := strings.CutPrefix(field, "worktree "); ok {
			folders = append(folders, folder)
		}
	}
	return c.repository(ctx, project, from, tree, folders...)
}

// repository says why what tree adds or changes in from is not written to a folder, since Git could
// take one that it is in for a repository, or "". It goes into folders, or into a new one.
func (c *Code) repository(ctx context.Context, project lanes.Project, from, tree string, folders ...string) (string, error) {
	all, err := c.added(ctx, project, noFiles, tree)
	if err != nil {
		return "", err
	}
	changed, err := c.added(ctx, project, from, tree)
	if err != nil {
		return "", err
	}
	gone, err := c.added(ctx, project, tree, from)
	if err != nil {
		return "", err
	}
	for _, folder := range folders {
		all = append(all, partsIn(folder, changed, gone)...)
	}
	return lanes.RepositoryRefusal(all, changed), nil
}

// partsIn returns what of a repository is around paths in folder, but for the files that are gone
// from there with the work. It can be something that Git ignores, or among the notes, which a worker
// writes too. At the top of folder Git finds the project's own .git first.
func partsIn(folder string, paths, gone []string) []string {
	var parts []string
	seen := map[string]bool{}
	for _, one := range paths {
		for at := path.Dir(one); at != "." && !seen[at]; at = path.Dir(at) {
			seen[at] = true
			for _, name := range lanes.RepositoryParts {
				part := path.Join(at, name)
				info, err := os.Lstat(filepath.Join(folder, filepath.FromSlash(part)))
				switch {
				case err != nil || slices.Contains(gone, part):
				case info.IsDir():
					parts = append(parts, part+"/")
				default:
					parts = append(parts, part)
				}
			}
		}
	}
	return parts
}

// added returns the paths that to has and from has not, or not so.
func (c *Code) added(ctx context.Context, project lanes.Project, from, to string) ([]string, error) {
	// With --name-only a name that starts with a space could come first, and in cuts that off.
	out, err := c.in(ctx, project, nil, "diff-tree", "-r", "--no-renames", "--diff-filter=d", "-z", from, to)
	var paths []string
	fields := strings.Split(out, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		paths = append(paths, fields[i+1])
	}
	return paths, err
}

// led returns the paths that the links at lanes.Pointers lead to in from, one link after another.
func (c *Code) led(ctx context.Context, project lanes.Project, from string) ([]string, error) {
	var led []string
	for _, at := range lanes.Pointers() {
		for range 10 { // links can go in a circle
			out, err := c.in(ctx, project, nil, "ls-tree", from, "--", at)
			entry := strings.Fields(out)
			if err != nil || len(entry) < 3 || entry[0] != "120000" {
				if err != nil {
					return nil, err
				}
				break
			}
			to, err := c.in(ctx, project, nil, "cat-file", "blob", entry[2])
			if err != nil {
				return nil, err
			}
			// One that leaves the code leads to nothing that work can change.
			if at = path.Join(path.Dir(at), to); path.IsAbs(to) || !filepath.IsLocal(at) {
				break
			}
			led = append(led, at)
		}
	}
	return led, nil
}

func (c *Code) person(ctx context.Context, project lanes.Project, who string) (name, email string, ok bool) {
	said, err := c.at(ctx, project.Code, "var", "GIT_"+who+"_IDENT")
	name, rest, ok := strings.Cut(said, " <")
	email, _, closed := strings.Cut(rest, ">")
	return name, email, err == nil && ok && closed
}

// move puts branch, which commit adds one step to, on commit. Where it is checked out, the
// files there follow, unless that would lose changes of the user's, or a file that Git ignores.
func (c *Code) move(ctx context.Context, project lanes.Project, branch, commit string) (lanes.Merged, error) {
	ref := "refs/heads/" + branch
	brought := lanes.Merged{Brought: lanes.Brought{Branch: branch, Commit: commit}}
	list, err := c.at(ctx, project.Code, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return lanes.Merged{}, err
	}
	for worktree := range strings.SplitSeq(list, "\x00\x00") {
		fields := strings.Split(strings.Trim(worktree, "\x00"), "\x00")
		dir, ok := strings.CutPrefix(fields[0], "worktree ")
		if !ok || !slices.Contains(fields, "branch "+ref) {
			continue
		}
		// Every filter is off, since one may run a program of the project's. A file that Git LFS
		// keeps then shows as its pointer until the user fetches it.
		settings, err := shared.Off(ctx, dir, `^filter\.`, "clean=", "smudge=", "process=", "required=false")
		if err != nil {
			return lanes.Merged{}, err
		}
		was, err := c.at(ctx, dir, "rev-parse", "--verify", ref)
		if err != nil {
			return lanes.Merged{}, err
		}
		unfold, err := c.fold(ctx, project, dir, was, commit)
		if err != nil {
			return lanes.Merged{}, err
		}
		_, err = c.at(ctx, dir, append(settings, "-c", "merge.autoStash=false", "merge", "--quiet", "--ff-only", "--no-verify-signatures", "--no-overwrite-ignore", commit)...)
		if err == nil {
			return brought, nil
		}
		if problem := unfold(); problem != nil {
			return lanes.Merged{}, errors.Join(err, problem)
		}
		// Git names each file that is in the way on a line that starts with a tab.
		var unsaved []string
		for line := range strings.Lines(err.Error()) {
			if file, ok := strings.CutPrefix(line, "\t"); ok {
				unsaved = append(unsaved, strings.TrimSpace(file))
			}
		}
		if unsaved != nil {
			return lanes.Merged{Unsaved: unsaved}, nil
		}
		return lanes.Merged{}, err
	}
	was, err := c.at(ctx, project.Code, "rev-parse", "--quiet", "--verify", ref)
	if err != nil { // it was on the code server only
		was = strings.Repeat("0", 40)
	}
	if _, err := c.at(ctx, project.Code, "update-ref", "-m", "qbs: bring in a worker's work", ref, commit, was); err != nil {
		return lanes.Merged{}, err
	}
	if strings.Trim(was, "0") == "" {
		// So Git says how far it is ahead. It works without.
		_, _ = c.at(ctx, project.Code, "branch", "--quiet", "--set-upstream-to=origin/"+branch, branch)
	}
	return brought, nil
}

// Copy implements lanes.Code. A link becomes a small file that says where it led, so none leads
// out of the folder.
func (c *Code) Copy(ctx context.Context, project lanes.Project, w lanes.Worker) (folder, refusal string, err error) {
	if refusal, err := c.repository(ctx, project, w.From.Commit, w.Made); err != nil || refusal != "" {
		return "", refusal, err
	}
	folder = filepath.Join(c.Folder.copies(project), cmp.Or(w.Item, "worker-"+w.ID))
	if err := errors.Join(os.RemoveAll(folder), os.MkdirAll(folder, 0o700)); err != nil {
		return "", "", err
	}
	index := filepath.Join(c.Folder.of(project), "copying-"+w.ID)
	defer os.Remove(index)
	for _, args := range [][]string{{"read-tree", w.Made}, {"checkout-index", "--all", "--force"}} {
		args = append([]string{"--git-dir", c.made(project), "--work-tree", folder, "-c", "core.bare=false", "-c", "core.symlinks=false", "-c", "core.longPaths=true"}, args...)
		if _, err := git(ctx, folder, append(slices.Clone(alone), "GIT_INDEX_FILE="+index), nil, args...); err != nil {
			return "", "", err
		}
	}
	here, _, err := c.Large(ctx, project, w.Made, w.Made)
	if err != nil || here == nil {
		return folder, "", err
	}
	// The files themselves take the places of their pointers.
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "", "", err
	}
	defer root.Close()
	return folder, "", c.read(ctx, project, here, func(file lanes.LargeFile, in io.Reader) error {
		out, err := root.Create(filepath.FromSlash(file.Path))
		if err != nil {
			return err
		}
		return errors.Join(shared.CopyLarge(out, in, file), out.Close())
	})
}
