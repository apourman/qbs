package data

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/data"
	names "github.com/apourman/qbs/core/shared/domain"
)

// Originals reads projects of this computer and of WSL.
//
// Git never runs in the project's own repository, where a setting can name a program to run and
// even a look writes. It runs in a stand-in: a repository elsewhere with copies of the small files
// that say where the branches are, no settings but plain ones, and the project's commits to read.
type Originals struct{}

// standIn is that repository.
type standIn struct {
	shared.Original
	// folder is the project's, and repository its .git.
	folder, repository string
	dir                string
	drop               func()
	config             projects.Config
	files              map[string][]byte
}

// longest is more than any of the small files has.
const longest = 1 << 30

// plain are the settings of the original that its stand-in needs to read it right. None names
// a program.
var plain = []string{"core.filemode", "core.ignorecase", "core.symlinks", "core.autocrlf", "core.eol", "core.precomposeunicode", "core.longpaths", "core.sparsecheckout", "core.sparsecheckoutcone", "index.sparse", "extensions.objectformat", "extensions.refstorage"}

// commit is the id of a commit, by SHA-1 or SHA-256.
var commit = regexp.MustCompile(`^([0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

// open makes the stand-in for the project in place.
func open(place names.Place) (*standIn, error) {
	from := shared.OpenOriginal(place)
	at, err := from.Real(place.Folder, from.Join(place.Folder, ".git"))
	if err != nil {
		return nil, err
	}
	switch folder, git := at[0], at[1]; {
	case folder.Path == "":
		return nil, projects.NoOriginal(fmt.Sprintf("There is no folder %s.", place))
	case !folder.Dir:
		return nil, projects.NoOriginal(fmt.Sprintf("%s is a file, not a folder.", place))
	case git.Path == "":
		return nil, projects.NoOriginal(fmt.Sprintf("%s is not the folder of a project that Git keeps. Choose the folder that has .git in it.", place))
	}
	s := &standIn{Original: from, folder: at[0].Path, repository: at[1].Path}
	if !at[1].Dir {
		if err := s.follow(); err != nil {
			return nil, err
		}
	}
	if err := s.make(); err != nil {
		return nil, err
	}
	return s, nil
}

// follow finds the repository of a folder whose .git is a file that names it.
func (s *standIn) follow() error {
	text, err := s.Read(s.repository, 1<<16)
	if err != nil {
		return err
	}
	to, _ := strings.CutPrefix(strings.TrimSpace(string(text)), "gitdir: ")
	at := s.from(s.folder, to)
	found, err := s.Real(at, s.Join(at, "commondir"), s.Join(at, "..", "..", ".."))
	if err != nil {
		return err
	}
	switch {
	case !found[0].Dir:
		return projects.NoOriginal(fmt.Sprintf("The repository of %s is not at %s any more.", s.folder, to))
	case found[1].Path != "":
		return projects.NoOriginal(fmt.Sprintf("%s is a worktree. Bring in the project's own folder, %s. The worktree's branch comes along.", s.folder, found[2].Path))
	}
	s.repository = found[0].Path
	return nil
}

// from returns path, which may start at dir.
func (s *standIn) from(dir, path string) string {
	if strings.HasPrefix(path, "/") || filepath.IsAbs(path) {
		return path
	}
	return s.Join(dir, path)
}

func (s *standIn) make() error {
	list, err := s.List(s.repository, nil, []string{"objects", "lfs", "modules", "hooks", "logs", "annex"})
	if err != nil {
		return err
	}
	var needs []string
	for _, entry := range list {
		top, rest, _ := strings.Cut(entry.Path, "/")
		_, file, _ := strings.Cut(rest, "/")
		switch {
		case entry.Dir || entry.Link != "":
		case rest == "" && (slices.Contains([]string{"HEAD", "packed-refs", "index", "shallow"}, top) || strings.HasPrefix(top, "sharedindex.")),
			top == "refs", top == "reftable", top == "info",
			top == "worktrees" && slices.Contains([]string{"HEAD", "index", "gitdir"}, file):
			needs = append(needs, entry.Path)
		}
	}
	s.files = map[string][]byte{}
	if at, err := s.Real(s.Join(s.repository, "objects", "info", "alternates")); err == nil && at[0].Path != "" {
		needs = append(needs, "objects/info/alternates")
	}
	err = s.Send(s.repository, needs, func(at string, content io.Reader) (err error) {
		s.files[at], err = io.ReadAll(io.LimitReader(content, longest))
		return err
	})
	if err != nil {
		return err
	}
	if s.config, err = s.settings(); err != nil {
		return err
	}
	if s.files["shallow"] != nil || s.config.One("extensions.partialclone") != "" {
		return projects.NoOriginal(fmt.Sprintf("%s has only a part of the project's history. Bring the project in from its code server instead: write the address of its repository.", s.folder))
	}
	put := maps.Clone(s.files)
	put["config"] = []byte(s.settingsFile())
	put["objects/info/alternates"] = []byte(quotedPath(s.Join(s.repository, "objects")) + "\n")
	for at := range s.files {
		if tree, ok := strings.CutSuffix(at, "/gitdir"); ok {
			put[tree+"/commondir"] = []byte("../..\n")
		}
	}
	// The commits can be in another repository too, and Git would go there wherever that is. So
	// each is looked at as Git reads it, and one that leads on to yet another is refused.
	for line := range strings.Lines(string(s.files["objects/info/alternates"])) {
		other := strings.TrimRight(line, "\r\n")
		if other == "" || other[0] == '#' {
			continue
		}
		at, err := s.Real(s.from(s.Join(s.repository, "objects"), other))
		if err != nil || !at[0].Dir || other[0] == '"' {
			return projects.NoOriginal(fmt.Sprintf("Some of the commits of %s are in %s, which is not there.", s.folder, other))
		}
		if on, err := s.Real(s.Join(at[0].Path, "info", "alternates")); err != nil || on[0].Path != "" {
			return projects.NoOriginal(fmt.Sprintf("Some of the commits of %s are in a repository that takes its own from another one. Bring the project in from its code server instead: write the address of its repository.", s.folder))
		}
	}
	if put["refs/heads/.keep"] = nil; s.files["HEAD"] == nil {
		return projects.NoOriginal(fmt.Sprintf("%s is not a repository that qbs can read.", s.repository))
	}
	s.dir, s.drop, err = s.Put(put)
	return err
}

// quotedPath is path as Git reads it from a file of paths, whatever signs it has.
func quotedPath(path string) string {
	return `"` + strings.NewReplacer(`\`, `/`, `"`, `\"`).Replace(path) + `"`
}

// settings reads the original's settings file, and no other that it names.
func (s *standIn) settings() (projects.Config, error) {
	var out strings.Builder
	if err := s.Git(&out, nil, "config", "--file", s.Join(s.repository, "config"), "--no-includes", "--null", "--list"); err != nil {
		return nil, err
	}
	return configIn(out.String()), nil
}

// configIn reads what git config --null --list says.
func configIn(said string) projects.Config {
	config := projects.Config{}
	for entry := range strings.SplitSeq(said, "\x00") {
		if name, value, _ := strings.Cut(entry, "\n"); name != "" {
			config[name] = append(config[name], value)
		}
	}
	return config
}

// inSettings writes a word between the quotes of a settings file.
var inSettings = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

func (s *standIn) settingsFile() string {
	text := "[core]\n\trepositoryformatversion = 1\n\tbare = false\n"
	for _, name := range plain {
		if value := s.config.One(name); value != "" {
			section, key, _ := strings.Cut(name, ".")
			text += fmt.Sprintf("[%s]\n\t%s = \"%s\"\n", section, key, inSettings.Replace(value))
		}
	}
	return text
}

// git runs Git in the stand-in, for the files in folder, which is the project's or a worktree's.
func (s *standIn) git(out io.Writer, in io.Reader, tree, folder string, args ...string) error {
	return s.Git(out, in, append([]string{
		"--git-dir=" + s.Join(s.dir, tree), "--work-tree=" + folder,
		// The user's own settings may name programs too.
		"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false",
	}, args...)...)
}

// says returns what Git prints in the stand-in.
func (s *standIn) says(args ...string) (string, error) {
	var out strings.Builder
	err := s.git(&out, nil, ".", s.folder, args...)
	return strings.TrimSpace(out.String()), err
}

// count returns the number that Git prints, or 0.
func (s *standIn) count(args ...string) int {
	said, _ := s.says(args...)
	n, _ := strconv.Atoi(said)
	return n
}

// branch returns the branch that the HEAD in the folder tree of the repository is on, or "".
func (s *standIn) branch(tree string) string {
	name, on := strings.CutPrefix(strings.TrimSpace(string(s.files[path.Join(tree, "HEAD")])), "ref: refs/heads/")
	if !on {
		return ""
	}
	return name
}

// Look implements projects.Originals.
func (Originals) Look(place names.Place, heads func(string) (projects.Heads, error)) (projects.Original, error) {
	s, err := open(place)
	if err != nil {
		return projects.Original{}, err
	}
	defer s.drop()
	found := projects.Original{Name: s.Base(s.folder), Branch: s.branch(".")}
	local, err := s.heads()
	if err != nil {
		return found, err
	}
	if _, err := s.says("rev-parse", "-q", "--verify", "HEAD^{commit}"); err != nil || len(local) == 0 {
		return found, projects.NoOriginal(fmt.Sprintf("Nothing was saved with Git in %s yet, so there is no project to bring in.", s.folder))
	}
	trees, folders := s.trees()
	// Each asks something else, and one call to WSL takes a while.
	return found, atOnce(
		func() (err error) { return s.behind(&found, trees, folders) },
		func() (err error) { found.Ignored, err = s.ignored(folders); return err },
		func() (err error) { return s.contents(&found, local) },
		func() error {
			found.Server.Address = projects.WithoutPassword(s.config.One("remote.origin.url"))
			var there projects.Heads
			if found.Server.Address != "" {
				if there, err = heads(s.config.One("remote.origin.url")); err != nil {
					found.Server.Problem = err.Error()
				}
			}
			if found.Server.Address == "" || found.Server.Problem != "" {
				for name := range local {
					found.Branches = append(found.Branches, projects.Branch{Name: name})
				}
			} else {
				found.Branches = s.compare(local, there.Commits)
			}
			slices.SortFunc(found.Branches, func(a, b projects.Branch) int { return strings.Compare(a.Name, b.Name) })
			return nil
		},
	)
}

// atOnce runs all of does at once, and returns what went wrong.
func atOnce(does ...func() error) error {
	problems := make([]error, len(does))
	var group sync.WaitGroup
	for i, do := range does {
		group.Go(func() { problems[i] = do() })
	}
	group.Wait()
	return errors.Join(problems...)
}

// heads returns the latest commit of each branch.
func (s *standIn) heads() (map[string]string, error) {
	said, err := s.says("for-each-ref", "--format=%(objectname) %(refname:lstrip=2)", "refs/heads")
	heads := map[string]string{}
	for line := range strings.Lines(said) {
		if commit, name, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			heads[name] = commit
		}
	}
	return heads, err
}

// compare compares the branches with those of the code server, whose commits may not be here.
func (s *standIn) compare(local, there map[string]string) []projects.Branch {
	branches := make([]projects.Branch, 0, len(local))
	var lock sync.Mutex
	add := func(branch projects.Branch) {
		lock.Lock()
		defer lock.Unlock()
		branches = append(branches, branch)
	}
	// Without any of what the folder heard of the server, nobody can say what is only here.
	heard, _ := s.says("for-each-ref", "--count=1", "refs/remotes/origin")
	var does []func() error
	turns := make(chan struct{}, 8)
	for name, commit := range local {
		branch := projects.Branch{Name: name}
		at, known := there[name]
		if at == commit {
			branches = append(branches, branch)
			continue
		}
		does = append(does, func() error {
			turns <- struct{}{}
			defer func() { <-turns }()
			if known {
				said, err := s.says("rev-list", "--left-right", "--count", commit+"..."+at, "--")
				if _, wrong := fmt.Sscan(said, &branch.Ahead, &branch.Behind); err != nil || wrong != nil {
					branch.Newer = true
				}
			}
			if !known || branch.Newer {
				// What the folder last heard of the server says which commits are only here.
				branch.New = !known
				if !known || heard != "" {
					branch.Ahead = s.count("rev-list", "--count", commit, "--not", "--remotes=origin", "--")
				}
			}
			add(branch)
			return nil
		})
	}
	_ = atOnce(does...)
	return branches
}

// behind finds what stays there.
func (s *standIn) behind(found *projects.Original, trees map[string]string, folders []string) (err error) {
	stays := &found.Behind
	stays.Settings = s.config.Stays()
	var lock sync.Mutex
	does := []func() error{
		func() (err error) { stays.Unsaved, err = s.unsaved(".", s.folder, folders); return err },
		func() error {
			if found.Branch == "" {
				stays.Loose = s.loose(".")
			}
			return nil
		},
		func() error {
			log, err := s.Read(s.Join(s.repository, "logs", "refs", "stash"), 1<<24)
			if err == nil {
				stays.Stashes = bytes.Count(log, []byte("\n"))
			}
			return nil
		},
		func() error {
			at, err := s.Real(s.Join(s.repository, "hooks"), s.Join(s.repository, "lfs", "objects"))
			if err != nil {
				return err
			}
			found.LargeFiles = at[1].Dir
			if !at[0].Dir {
				return nil
			}
			hooks, err := s.List(s.repository, []string{"hooks"}, nil)
			for _, hook := range hooks {
				if !hook.Dir && !strings.HasSuffix(hook.Path, ".sample") {
					stays.Hooks = append(stays.Hooks, path.Base(hook.Path))
				}
			}
			return err
		},
	}
	turns := make(chan struct{}, 8)
	for tree, folder := range trees {
		does = append(does, func() error {
			turns <- struct{}{}
			defer func() { <-turns }()
			one := projects.Tree{Folder: folder, Branch: s.branch(tree)}
			if unsaved, err := s.unsaved(tree, folder, folders); err == nil { // else it is only named
				one.Unsaved = len(unsaved)
			}
			if one.Branch == "" {
				one.Loose = s.loose(tree)
			}
			lock.Lock()
			defer lock.Unlock()
			stays.Trees = append(stays.Trees, one)
			return nil
		})
	}
	err = atOnce(does...)
	slices.SortFunc(stays.Trees, func(a, b projects.Tree) int { return strings.Compare(a.Folder, b.Folder) })
	return err
}

// trees returns the folders of the open worktrees, by where the repository keeps them, and all of
// those folders.
func (s *standIn) trees() (trees map[string]string, folders []string) {
	trees = map[string]string{}
	for at, text := range s.files {
		if tree, ok := strings.CutSuffix(at, "/gitdir"); ok {
			trees[tree] = s.Dir(s.from(s.Join(s.repository, tree), strings.TrimSpace(string(text))))
		}
	}
	keys := slices.Sorted(maps.Keys(trees))
	at := make([]string, len(keys))
	for i, tree := range keys {
		at[i] = trees[tree]
	}
	found, err := s.Real(at...)
	for i, tree := range keys {
		if err != nil || !found[i].Dir { // its folder is gone, and only Git remembers it
			delete(trees, tree)
			continue
		}
		trees[tree] = found[i].Path
		folders = append(folders, found[i].Path)
	}
	return trees, folders
}

// ours reports whether what is at path below folder is brought in on its own, as the project's
// notes are, or is or holds a worktree.
func (s *standIn) ours(folder, path string, trees []string) bool {
	top, _, _ := strings.Cut(path, "/")
	if folder == s.folder && strings.HasPrefix(top, ".") && slices.Contains(names.NoteFolders, top[1:]) || path == ".claude/worktrees/" {
		return true
	}
	at := slashed(s.Join(folder, path))
	return slices.ContainsFunc(trees, func(tree string) bool {
		tree = slashed(tree)
		return tree == at && tree != slashed(folder) || strings.HasPrefix(tree, at+"/")
	})
}

func slashed(path string) string { return strings.TrimSuffix(strings.ReplaceAll(path, `\`, "/"), "/") }

// unsaved returns the files in folder with changes that no commit has. Git does not look into
// other repositories inside, since it would run there.
func (s *standIn) unsaved(tree, folder string, trees []string) ([]string, error) {
	var out strings.Builder
	if err := s.git(&out, nil, tree, folder, "status", "--porcelain", "-z", "--no-renames", "--untracked-files=normal", "--ignore-submodules=all"); err != nil {
		return nil, err
	}
	var files []string
	for entry := range strings.SplitSeq(out.String(), "\x00") {
		if len(entry) > 3 && !s.ours(folder, entry[3:], trees) {
			files = append(files, entry[3:])
		}
	}
	return files, nil
}

// loose counts the commits that the HEAD of tree is on and no branch has.
func (s *standIn) loose(tree string) int {
	// The file can say anything, and Git would take a word such as --output as a choice.
	head := strings.TrimSpace(string(s.files[path.Join(tree, "HEAD")]))
	if !commit.MatchString(head) {
		return 0
	}
	return s.count("rev-list", "--count", head, "--not", "--branches", "--remotes", "--tags", "--")
}

// ignored lists what Git leaves out, a folder once when it leaves out all of it.
func (s *standIn) ignored(trees []string) ([]projects.Ignored, error) {
	var out strings.Builder
	if err := s.git(&out, nil, ".", s.folder, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z"); err != nil {
		return nil, err
	}
	var paths []string
	for at := range strings.SplitSeq(out.String(), "\x00") {
		if at != "" && !s.ours(s.folder, at, trees) {
			paths = append(paths, at)
		}
	}
	// Git also names a folder in which nothing but what it leaves out is, beside that.
	paths = slices.DeleteFunc(slices.Clone(paths), func(at string) bool {
		return slices.ContainsFunc(paths, func(other string) bool {
			return other != at && strings.HasSuffix(at, "/") && strings.HasPrefix(other, at)
		})
	})
	if len(paths) == 0 {
		return nil, nil
	}
	entries, err := s.List(s.folder, withoutSlash(paths), nil)
	if err != nil {
		return nil, err
	}
	list := make([]projects.Ignored, len(paths))
	place := map[string]int{}
	for i, at := range paths {
		list[i] = projects.Ignored{Path: at, Kind: projects.KindOf(at)}
		place[strings.TrimSuffix(at, "/")] = i
	}
	inside := make([][]string, len(paths))
	for _, entry := range entries {
		// It is in the one of paths that it starts with.
		at := entry.Path
		i, ok := place[at]
		for !ok && at != "." {
			at = path.Dir(at)
			i, ok = place[at]
		}
		if !ok {
			continue
		}
		inside[i] = append(inside[i], entry.Path)
		if entry.Closed {
			list[i].Refusal = fmt.Sprintf("You may not read %s.", entry.Path)
		}
		if !entry.Dir {
			list[i].Files++
			if entry.Link == "" {
				list[i].Bytes += entry.Size
			}
		}
	}
	if runtime.GOOS == "windows" {
		for i := range list {
			if unfit := names.Unfit(inside[i]); len(unfit) > 0 && list[i].Refusal == "" {
				list[i].Refusal = names.UnfitRefusal(unfit)
			}
		}
	}
	return list, nil
}

func withoutSlash(paths []string) []string {
	bare := make([]string, len(paths))
	for i, at := range paths {
		bare[i] = strings.TrimSuffix(at, "/")
	}
	return bare
}

// contents looks through the files of the latest commit.
func (s *standIn) contents(found *projects.Original, local map[string]string) error {
	var out strings.Builder
	if err := s.git(&out, nil, ".", s.folder, "ls-tree", "-r", "-z", "HEAD"); err != nil {
		return err
	}
	var files []string
	for entry := range strings.SplitSeq(out.String(), "\x00") {
		about, name, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		files = append(files, name)
		switch mode, _, _ := strings.Cut(about, " "); mode {
		case "120000":
			found.Links++
		case "160000":
			found.Modules = append(found.Modules, name)
		}
	}
	if runtime.GOOS == "windows" {
		found.Unfit = append(names.Unfit(files), names.Unfit(slices.Sorted(maps.Keys(local)))...)
	}
	return nil
}
