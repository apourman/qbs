package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/data"
	names "github.com/apourman/qbs/core/shared/domain"
)

// Copies are the projects brought in to Folder.
type Copies struct{ Folder string }

// bringing is the setting in a copy's own Git settings that says where it is brought in from,
// until that is done.
const bringing = "qbs.bringing"

// largeFile is what Git LFS keeps: folders and files named by numbers.
var largeFile = regexp.MustCompile(`^lfs(/objects(/[0-9a-f]+)*)?$`)

// gits is a folder that Windows takes for Git's own.
var gits = regexp.MustCompile(`(?i)^(\.git|git~\d+)(/|$)`)

// long is how long history may take to come, from a slow server too.
const long = 2 * time.Hour

func (c Copies) at(name string) string       { return filepath.Join(c.Folder, name) }
func (c Copies) building(name string) string { return filepath.Join(c.Folder, ".qbs-new-"+name) }

// Unfinished implements projects.Copies.
func (c Copies) Unfinished(name string) string {
	// A folder inside another repository must not answer with that one's.
	if _, err := os.Lstat(filepath.Join(c.at(name), ".git")); err != nil {
		return ""
	}
	from, _ := git(c.at(name), nil, "config", "--local", "--default", "", "--get", bringing)
	return from
}

// CodeHere implements projects.Copies.
func (c Copies) CodeHere(name string) (string, bool) {
	_, err := os.Lstat(c.at(name))
	return c.at(name), err == nil
}

// Begin implements projects.Copies.
func (c Copies) Begin(name, from string) (string, error) {
	dir := c.building(name)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return "", err
	}
	settings := [][]string{{"init", "-q", "-b", "main"}, {"config", bringing, from}}
	if runtime.GOOS == "windows" {
		// Its files are to be the same as where it was, to the last byte, and may be deep down.
		settings = append(settings, []string{"config", "core.autocrlf", "false"}, []string{"config", "core.eol", "lf"}, []string{"config", "core.longpaths", "true"})
		if links(dir) {
			settings = append(settings, []string{"config", "core.symlinks", "true"})
		}
	}
	for _, args := range settings {
		if _, err := git(dir, nil, args...); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// links reports whether this user may make links in dir.
func links(dir string) bool {
	at := filepath.Join(dir, ".qbs-link")
	err := os.Symlink("nowhere", at)
	_ = os.Remove(at)
	return err == nil
}

// History implements projects.Copies.
func (c Copies) History(place names.Place, dir string) (address, branch string, err error) {
	s, err := open(place)
	if err != nil {
		return "", "", err
	}
	defer s.drop()
	packed := filepath.Join(dir, ".git", "qbs-history")
	defer os.Remove(packed)
	file, err := os.Create(packed)
	if err != nil {
		return "", "", err
	}
	// Stashes stay behind, and what other programs keep among the branches.
	err = s.git(file, nil, ".", s.folder, "bundle", "create", "-q", "-", "--branches", "--tags", "--exclude=*/HEAD", "--remotes", "--glob=refs/notes")
	if err = errors.Join(err, file.Close()); err != nil {
		return "", "", err
	}
	var specs []string
	for _, kind := range []string{"heads", "tags", "remotes", "notes"} {
		specs = append(specs, "+refs/"+kind+"/*:refs/"+kind+"/*")
	}
	if err := patiently(dir, nil, append([]string{"fetch", "-q", "--no-tags", "--update-head-ok", packed}, specs...)...); err != nil {
		return "", "", err
	}
	if exclude := s.files["info/exclude"]; exclude != nil {
		if err := os.WriteFile(filepath.Join(dir, ".git", "info", "exclude"), exclude, 0o644); err != nil {
			return "", "", err
		}
	}
	// Large files are no part of the history. They are named by what is in them, so these are
	// right whatever becomes of the original meanwhile.
	if large, err := s.Real(s.Join(s.repository, "lfs", "objects")); err == nil && large[0].Dir {
		_, err := shared.Bringing{From: s.Original, Dir: s.repository, To: filepath.Join(dir, ".git"), Name: func(at string) string {
			if !largeFile.MatchString(at) {
				return "" // a name that could lead to Git's own settings or programs
			}
			return at
		}}.Bring(func() ([]shared.Entry, error) {
			return s.List(s.repository, []string{"lfs/objects"}, nil)
		})
		if err != nil {
			return "", "", err
		}
	}
	// Its files are to be as they were there, with the same ends of their lines.
	usualEnd := "lf"
	if !place.WSL {
		usualEnd = "native"
	}
	for name, unset := range map[string]string{"core.autocrlf": "false", "core.eol": usualEnd} {
		value, err := s.says("config", "--default", unset, "--get", name)
		if err == nil {
			_, err = git(dir, nil, "config", name, value)
		}
		if err != nil {
			return "", "", err
		}
	}
	return s.config.One("remote.origin.url"), s.branch("."), configure(dir, s.config.Comes())
}

// configure puts the settings that come along in the repository in dir.
func configure(dir string, comes projects.Config) error {
	for name, values := range comes {
		for i, value := range values {
			args := []string{"config", "--add", name, value}
			if i == 0 {
				args[1] = "--replace-all"
			}
			if _, err := git(dir, nil, args...); err != nil {
				return err
			}
		}
		if remote, ok := strings.CutSuffix(name, ".url"); ok {
			short := strings.TrimPrefix(remote, "remote.")
			if _, err := git(dir, nil, "config", "--replace-all", remote+".fetch", "+refs/heads/*:refs/remotes/"+short+"/*"); err != nil {
				return err
			}
		}
	}
	return nil
}

// patiently runs Git for as long as history takes.
func patiently(dir string, env []string, args ...string) error {
	ctx, cancel := context.WithTimeoutCause(context.Background(), long, fmt.Errorf("Git did not finish within %v", long))
	defer cancel()
	_, err := runUntil(ctx, io.Discard, dir, append(alone, env...), "git", args...)
	return err
}

// Compare implements projects.Copies.
func (Copies) Compare(dir string) ([]projects.Branch, error) {
	said, err := git(dir, nil, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads")
	if err != nil {
		return nil, err
	}
	var branches []projects.Branch
	for _, name := range strings.Fields(said) {
		branch := projects.Branch{Name: name}
		said, err := git(dir, nil, "rev-list", "--left-right", "--count", "refs/heads/"+name+"...refs/remotes/origin/"+name, "--")
		if _, wrong := fmt.Sscan(said, &branch.Ahead, &branch.Behind); err != nil || wrong != nil {
			branch.New = true
		}
		branches = append(branches, branch)
	}
	return branches, nil
}

// Take implements projects.Copies.
func (Copies) Take(dir, branch string) error {
	_, err := git(dir, nil, "update-ref", "refs/heads/"+branch, "refs/remotes/origin/"+branch)
	return err
}

// CheckOut implements projects.Copies.
func (Copies) CheckOut(dir, branch string) (texts, small int, err error) {
	// Git makes no branch of such a name, but reads one from a file that was written by hand.
	if strings.HasPrefix(branch, "-") {
		return 0, 0, fmt.Errorf("qbs does not check out a branch named %s, since Git would take that for a choice. Rename the branch, and bring the project in again.", branch)
	}
	// Without this the user's Git LFS would end it at the first large file that the server lacks.
	if err := patiently(dir, []string{"GIT_LFS_SKIP_DOWNLOAD_ERRORS=1"}, "checkout", "-q", "-f", branch, "--"); err != nil {
		return 0, 0, err
	}
	linked, err := git(dir, nil, "config", "--type=bool", "--default", "true", "--get", "core.symlinks")
	if err != nil {
		return 0, 0, err
	}
	files, err := git(dir, nil, "ls-files", "--stage", "-z")
	if err != nil {
		return 0, 0, err
	}
	paths := map[string][]string{} // by what is in them
	for entry := range strings.SplitSeq(files, "\x00") {
		about, path, _ := strings.Cut(entry, "\t")
		switch mode, rest, _ := strings.Cut(about, " "); {
		case mode == "120000" && linked != "true":
			texts++
		case strings.HasPrefix(mode, "100"):
			object, _, _ := strings.Cut(rest, " ")
			paths[object] = append(paths[object], path)
		}
	}
	small, err = pointersIn(dir, paths)
	return texts, small, err
}

// came is the setting in a copy's own Git settings that says what came of bringing its code.
const came = "qbs.came"

// Settle implements projects.Copies.
func (c Copies) Settle(name string, brought projects.CodeBrought) error {
	text, err := json.Marshal(brought)
	if err != nil {
		return err
	}
	if _, err := git(c.building(name), nil, "config", came, string(text)); err != nil {
		return err
	}
	return shared.Rename(c.building(name), c.at(name))
}

// Brought implements projects.Copies.
func (c Copies) Brought(name string) (brought projects.CodeBrought) {
	if said, err := git(c.at(name), nil, "config", "--local", "--get", came); err == nil {
		_ = json.Unmarshal([]byte(said), &brought)
	}
	return brought
}

// Files implements projects.Copies.
func (Copies) Files(place names.Place, dir string, paths []string, report func(int)) (int, []string, error) {
	from := shared.OpenOriginal(place)
	folder, err := from.Real(place.Folder)
	if err != nil {
		return 0, nil, err
	}
	bare := withoutSlash(paths)
	if runtime.GOOS == "windows" {
		list, err := from.List(folder[0].Path, bare, nil)
		if err != nil {
			return 0, nil, err
		}
		var all []string
		for _, entry := range list {
			all = append(all, entry.Path)
		}
		if unfit := names.Unfit(all); len(unfit) > 0 {
			return 0, nil, errors.New(names.UnfitRefusal(unfit))
		}
	}
	name := func(at string) string {
		if runtime.GOOS == "windows" && gits.MatchString(at) {
			return ""
		}
		return at
	}
	done, err := shared.Bringing{From: from, Dir: folder[0].Path, To: dir, Name: name, Report: report}.Bring(func() ([]shared.Entry, error) {
		return from.List(folder[0].Path, bare, nil)
	})
	return done.Files, done.Links, err
}

// Finish implements projects.Copies.
func (c Copies) Finish(name string) error {
	_, err := git(c.at(name), nil, "config", "--local", "--unset-all", bringing)
	_, _ = git(c.at(name), nil, "config", "--local", "--unset-all", came)
	return err
}

// CodeServers are the user's Forgejo and GitHub, and any other that Git reaches here.
type CodeServers struct {
	Forgejo Forgejo
	GitHub  GitHub
	// Moved says that a project's own address may not work here, since this computer has no
	// keys of the one that it comes from. Then it gets the web address, as New project sets it.
	Moved bool
}

// alone keeps Git from asking on a terminal, also through SSH.
var alone = []string{"GIT_TERMINAL_PROMPT=0", "SSH_ASKPASS_REQUIRE=force", "SSH_ASKPASS=false"}

// route is how Git reaches one repository.
type route struct {
	server, url string
	env         []string
	settings    []string
	// webOnly says that no key opens it, so that a project has to sign in at its web address.
	webOnly bool
	// clean takes secrets out of what Git says, and keep signs in from then on.
	clean func(error) error
	keep  func(dir string) error
}

// to finds the way to address. The user's own servers are reached as they are signed in to there.
func (c CodeServers) to(address string) (route, error) {
	host, name := projects.Owned(address)
	asItIs := func(dir string) error { return setOrigin(dir, address) }
	plain := route{server: host, url: address, clean: func(err error) error { return err }, keep: asItIs}
	to := plain
	if !projects.Reachable(address) {
		return to, fmt.Errorf("qbs does not go to an address such as %s.", projects.WithoutPassword(address))
	}
	if host == "github.com" {
		to.server = "GitHub"
		if _, err := c.GitHub.Account(); err != nil {
			return to, nil // Git may be signed in there by itself
		}
		to.url = web + "/" + name + ".git"
		to.env, to.settings = ghEnv, signedInTo(to.url)
		to.keep = func(dir string) error {
			return errors.Join(setOrigin(dir, to.url), signsIn(dir, web, signedIn, to.url))
		}
	} else {
		there, ours, err := c.Forgejo.reaches(address)
		if err != nil {
			return plain, err
		}
		if !ours {
			return plain, nil
		}
		to = there
	}
	// GitHub's web address needs gh to sign in there, also where the keys are.
	if !c.Moved && !to.webOnly && (host != "github.com" || !strings.HasPrefix(address, "http")) {
		to.keep = asItIs // the keys that it is reached with are here
	}
	return to, nil
}

// setOrigin has origin be address in dir.
func setOrigin(dir, address string) error {
	return configure(dir, projects.Config{"remote.origin.url": {address}})
}

// git runs Git on the route r.
func (r route) git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeoutCause(context.Background(), long, fmt.Errorf("%s did not finish within %v", r.server, long))
	defer cancel()
	var settings []string
	for _, setting := range r.settings {
		settings = append(settings, "-c", setting)
	}
	out, err := runUntil(ctx, io.Discard, dir, slices.Concat(alone, r.env), "git", append(settings, args...)...)
	if err != nil {
		err = r.clean(err)
	}
	return out, err
}

// Heads implements projects.CodeServers.
func (c CodeServers) Heads(address string) (projects.Heads, error) {
	heads := projects.Heads{Commits: map[string]string{}}
	to, err := c.to(address)
	if err != nil {
		return heads, err
	}
	// Without --git-dir the settings of a repository that the folder is in would count.
	said, err := to.git(os.TempDir(), "--git-dir="+os.DevNull, "ls-remote", "--symref", to.url, "HEAD", "refs/heads/*")
	if err != nil {
		return heads, unreached(to.server, err)
	}
	for line := range strings.Lines(said) {
		value, ref, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if usual, ok := strings.CutPrefix(value, "ref: refs/heads/"); ok {
			heads.Usual = usual
		} else if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			heads.Commits[name] = value
		}
	}
	return heads, nil
}

func unreached(server string, err error) error {
	return fmt.Errorf("%s did not answer. Git says: %s", server, strings.TrimPrefix(err.Error(), "git: "))
}

// Fetch implements projects.CodeServers.
func (c CodeServers) Fetch(dir, address string, tags bool) error {
	to, err := c.to(address)
	if err != nil {
		return err
	}
	between, err := standBetween(dir, partial{}) // qbs made it, so it has all of its files
	if err != nil {
		return err
	}
	defer between.drop()
	to.env = slices.Concat(to.env, between.env)
	// The user can have settings for what comes from address. Git takes a tag that is new for what it
	// fetches, and leaves the others as they are.
	what := slices.Concat(between.still, []string{"-c", "remote.origin.url=" + projects.WithoutPassword(address),
		"fetch", "-q", "--no-recurse-submodules", to.url, "+refs/heads/*:refs/remotes/origin/*"})
	if tags {
		what = append(what, "refs/tags/*:refs/tags/*")
	}
	if _, err = to.git(dir, what...); err != nil {
		err = unreached(to.server, err)
	}
	return errors.Join(err, between.tell())
}

// Connect implements projects.CodeServers.
func (c CodeServers) Connect(dir, address string) (string, error) {
	to, err := c.to(address)
	if err != nil {
		return "", err
	}
	if err := to.keep(dir); err != nil {
		return to.server, err
	}
	// As any program does there from now on.
	ctx, cancel := context.WithTimeoutCause(context.Background(), patience, fmt.Errorf("%s did not answer within %v", to.server, patience))
	defer cancel()
	if _, err := runUntil(ctx, io.Discard, dir, alone, "git", "ls-remote", "--heads", "origin"); err != nil {
		return to.server, unreached(to.server, to.clean(err))
	}
	return to.server, nil
}
