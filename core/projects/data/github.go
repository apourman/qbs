package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// GitHub is reached through the gh program, as the account it is signed in to. Settings
// say whether the user lets qbs use it.
type GitHub struct{ Settings Settings }

// ghEnv keeps gh from asking, and from taking another host for GitHub.
var ghEnv = []string{"GH_PROMPT_DISABLED=1", "NO_COLOR=1", "GH_HOST=github.com"}

func gh(args ...string) (string, error) {
	out, err := run("", ghEnv, "gh", args...)
	if err != nil && strings.Contains(err.Error(), "error connecting") {
		err = noReply(noAnswer)
	}
	return out, err
}

// web is GitHub's address, and signedIn what Git runs to sign in there as gh does.
const (
	web      = "https://github.com"
	signedIn = "!gh auth git-credential"
)

// installers are the programs that add software to a computer, and how each adds gh:
// those of Linux, and winget on Windows. Apt knows no software at all until its first
// update.
var installers = [][2]string{
	{"apt", "sudo apt update && sudo apt install gh"},
	{"dnf", "sudo dnf install gh"},
	{"pacman", "sudo pacman -S github-cli"},
	{"zypper", "sudo zypper install gh"},
	{"winget", "winget install --id GitHub.cli --source winget"},
}

const (
	notConnected = projects.NotConnected("GitHub is not connected.")
	noAnswer     = "GitHub does not answer. Is this computer online?"
)

// Account returns the account gh uses, if qbs may use it.
func (g GitHub) Account() (string, error) {
	settings, err := g.Settings.Settings()
	if err != nil {
		return "", projects.NotConnected(err.Error())
	}
	// Connecting again needs gh too, so its absence comes first.
	if err := installed(); err != nil {
		return "", err
	}
	if settings.NoGitHub {
		return "", notConnected
	}
	return g.SignedIn()
}

// installed returns a NotInstalled when there is no gh.
func installed() error {
	if _, err := exec.LookPath("gh"); err == nil {
		return nil
	}
	// Its installer for Windows adds its folder to a PATH that qbs, which already runs,
	// does not see. Git has to find it too.
	if dir := filepath.Join(os.Getenv("ProgramFiles"), "GitHub CLI"); runtime.GOOS == "windows" && filepath.IsAbs(dir) {
		if _, err := os.Stat(filepath.Join(dir, "gh.exe")); err == nil {
			return os.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+dir)
		}
	}
	for _, installer := range installers {
		// Some other program may bring an apt or a pacman to Windows.
		if (installer[0] == "winget") != (runtime.GOOS == "windows") {
			continue
		}
		if _, err := exec.LookPath(installer[0]); err == nil {
			return projects.NotInstalled(installer[1])
		}
	}
	return projects.NotInstalled("")
}

// SignedIn returns the account gh uses.
func (GitHub) SignedIn() (string, error) {
	if err := installed(); err != nil {
		return "", err
	}
	account, err := gh("api", "user", "--hostname", "github.com", "--jq", ".login")
	switch exit := (*exec.ExitError)(nil); {
	case err == nil:
	case errors.As(err, &exit) && exit.ExitCode() == 4, // gh's own code for this
		strings.Contains(err.Error(), "Requires authentication"): // it knows only another host
		return "", notConnected
	case strings.Contains(err.Error(), "HTTP 401"):
		return "", projects.NeedsToken("GitHub no longer accepts the sign-in. Sign in again.")
	case err.Error() == noAnswer:
		return "", err
	default:
		// Gh starts with its own name, as run does.
		return "", errors.New("GitHub did not say who you are. Check again later. " + strings.TrimPrefix(err.Error(), "gh: "))
	}
	return account, nil
}

// oneTimeCode is what the user types on GitHub.
var oneTimeCode = regexp.MustCompile(`\b[0-9A-Z]{4}-[0-9A-Z]{4}\b`)

// showsCode calls itself with the code in what gh says. Gh writes that line in one piece.
type showsCode func(code string)

func (show showsCode) Write(said []byte) (int, error) {
	if code := oneTimeCode.Find(said); code != nil {
		show(string(code))
	}
	return len(said), nil
}

// signingIn ends the sign-in that waits for the user, if any.
var signingIn struct {
	sync.Mutex
	stop context.CancelCauseFunc
}

// SignIn has gh ask GitHub for a code and wait for the user. Gh keeps the sign-in. No gh
// waits once ctx ends or another sign-in starts.
func (GitHub) SignIn(ctx context.Context, show func(code string)) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	signingIn.Lock()
	if signingIn.stop != nil {
		signingIn.stop(errors.New("Another code was asked for since. This one no longer counts."))
	}
	signingIn.stop = stop
	signingIn.Unlock()

	// Without the right "workflow", which gh does not ask for by itself, GitHub refuses
	// code that has workflow files.
	_, err := runUntil(ctx, showsCode(show), "", ghEnv, "gh", "auth", "login", "--hostname", "github.com", "--web", "--scopes", "workflow")
	if err == nil || ctx.Err() != nil {
		return err
	}
	said := err.Error()
	last := said[strings.LastIndex(said, "\n")+1:] // the code comes before it
	switch {
	case strings.Contains(said, "environment variable"):
		return errors.New("qbs was started with GH_TOKEN or GITHUB_TOKEN set, and gh uses nothing else then. Remove it and start qbs again.")
	case strings.Contains(last, `Post "`): // how Go names a request that got no answer
		return errors.New(noAnswer)
	case strings.Contains(last, "deadline exceeded"), strings.Contains(last, "expired_token"):
		return errors.New("The code ran out before it was used.")
	case strings.Contains(last, "access_denied"):
		return errors.New("GitHub says that you did not allow it.")
	}
	return errors.New("This did not work. gh says: " + last)
}

// Repository returns the account's repository called slug.
func (g GitHub) Repository(slug string) (projects.Repository, error) {
	owner, err := g.Account()
	if err != nil {
		return projects.Repository{}, err
	}
	return view(owner + "/" + slug)
}

// Look returns the repository called by its owner and name.
func (g GitHub) Look(name string) (projects.Repository, error) {
	if _, err := g.Account(); err != nil {
		return projects.Repository{}, err
	}
	return view(name)
}

// Repositories returns the account's own, but for forks, the latest changed first.
func (g GitHub) Repositories() ([]projects.Repository, error) {
	owner, err := g.Account()
	if err != nil {
		return nil, err
	}
	out, err := gh("repo", "list", owner, "--source", "--limit", "1000", "--json", "nameWithOwner,isPrivate,isEmpty")
	if err != nil {
		return nil, err
	}
	var found []struct {
		NameWithOwner      string
		IsPrivate, IsEmpty bool
	}
	if err := json.Unmarshal([]byte(out), &found); err != nil {
		return nil, err
	}
	all := make([]projects.Repository, len(found))
	for i, one := range found {
		all[i] = projects.Repository{Name: one.NameWithOwner, Private: one.IsPrivate, Empty: one.IsEmpty, Address: web + "/" + one.NameWithOwner + ".git"}
	}
	return all, nil
}

// view asks GitHub about the repository called name.
func view(name string) (projects.Repository, error) {
	found := projects.Repository{Name: name, Address: web + "/" + name + ".git"}
	none := fmt.Errorf("GitHub has no %s: %w", found.Name, fs.ErrNotExist)
	out, err := gh("repo", "view", found.Name, "--json", "nameWithOwner,isPrivate,isEmpty")
	if err != nil {
		if strings.Contains(err.Error(), "Could not resolve to a Repository") {
			err = none
		}
		return found, err
	}
	var is struct {
		NameWithOwner      string
		IsPrivate, IsEmpty bool
	}
	if err := json.Unmarshal([]byte(out), &is); err != nil {
		return found, err
	}
	// GitHub answers with a repository that had this name once. The name is free.
	if !strings.EqualFold(is.NameWithOwner, found.Name) {
		return found, none
	}
	found.Private, found.Empty = is.IsPrivate, is.IsEmpty
	return found, nil
}

// Create makes a private repository.
func (g GitHub) Create(slug, about string) (projects.Repository, error) {
	owner, err := g.Account()
	if err != nil {
		return projects.Repository{}, err
	}
	name := owner + "/" + slug
	made := projects.Repository{Name: name, Private: true, Empty: true, Address: web + "/" + name + ".git"}
	// GitHub takes a description of one line and 350 characters. The README has it whole.
	line := []rune(strings.Join(strings.Fields(about), " "))
	if len(line) > 350 {
		line = append(line[:349], '…')
	}
	if _, err = gh("repo", "create", made.Name, "--private", "--description", string(line)); err != nil {
		err = fmt.Errorf("The repository %s was not made on GitHub. %w", made.Name, err)
	}
	return made, err
}

// Push signs in as gh does and in no other way, so that the code goes in as the account
// that made the repository. Git in dir does the same from then on, since a user who is new
// to this has no other way, and one who has Git use SSH may have a key that is locked.
func (GitHub) Push(dir string, to projects.Repository) error {
	err := publish(dir, ghEnv, to.Address, to.Address, signedInTo(to.Address)...)
	switch {
	case err == nil: // as gh auth setup-git does for every project
		return signsIn(dir, web, signedIn, to.Address)
	case strings.Contains(err.Error(), "without `workflow` scope"):
		return errors.New("GitHub refused its workflow files, because this sign-in may not send them. Run this in a terminal, then try again: " + projects.AllowWorkflows)
	case strings.Contains(err.Error(), "unable to access") && !strings.Contains(err.Error(), "returned error"),
		strings.Contains(err.Error(), "did not finish"):
		return errors.New(noAnswer)
	}
	return errors.New("GitHub did not take it. Git says: " + strings.TrimPrefix(err.Error(), "git: "))
}

// signedInTo is what has Git sign in at address as gh does, and in no other way.
func signedInTo(address string) []string {
	return []string{"credential.helper=", "credential." + web + ".helper=" + signedIn,
		// The user may have Git use SSH instead, with a key that is locked now. The
		// longest rule wins, and none is longer than the whole address.
		"url." + address + ".insteadOf=" + address}
}

// signsIn has Git in dir sign in at web with the credential helper from then on, and
// reach the repository at address as it is written.
func signsIn(dir, web, helper, address string) error {
	// The empty one leaves out the user's others, or Git would hand them the token to keep.
	if _, err := git(dir, nil, "config", "--replace-all", "credential."+web+".helper", ""); err != nil {
		return err
	}
	for _, setting := range [][2]string{
		{"credential." + web + ".helper", helper},
		// The longest rule wins here too, over the user's own for SSH.
		{"url." + address + ".insteadOf", address},
		{"url." + address + ".pushInsteadOf", address},
	} {
		// Adding only the value that is missing keeps a second try from adding it again.
		if _, err := git(dir, nil, "config", "--replace-all", setting[0], setting[1], "^"+regexp.QuoteMeta(setting[1])+"$"); err != nil {
			return err
		}
	}
	return nil
}

// Allow adds key to the repository as a deploy key that may write to it.
func (GitHub) Allow(to projects.Repository, key string) error {
	keys := "repos/" + to.Name + "/keys"
	known, err := gh("api", keys, "--jq", ".[].key")
	if err != nil {
		return err
	}
	// GitHub drops the comment after a key's type and value.
	if parts := strings.Fields(key); len(parts) >= 2 {
		key = parts[0] + " " + parts[1]
	}
	for _, line := range strings.Split(known, "\n") {
		if line == key {
			return nil
		}
	}
	// A copy that was switched off leaves its key behind, and what takes a name only once, as
	// a Forgejo does, would refuse the next one under the same.
	title := "Forgejo, to keep this copy up to date (" + key[max(0, len(key)-12):] + ")"
	_, err = gh("api", keys, "-f", "title="+title, "-f", "key="+key, "-F", "read_only=false")
	return err
}

// Head returns the latest commit of branch.
func (GitHub) Head(of projects.Repository, branch string) (string, error) {
	head, err := gh("api", "repos/"+of.Name+"/commits/"+branch, "--jq", ".sha")
	// GitHub answers 409 while the repository is empty and 422 or 404 without
	// the branch.
	if err != nil && (strings.Contains(err.Error(), "HTTP 409") || strings.Contains(err.Error(), "HTTP 422") || strings.Contains(err.Error(), "HTTP 404")) {
		return "", nil
	}
	return head, err
}

// Branches returns each branch of of with its latest commit.
func (GitHub) Branches(of projects.Repository) (map[string]string, error) {
	return commits(of, "branches")
}

// Tags returns each tag of of with its commit.
func (GitHub) Tags(of projects.Repository) (map[string]string, error) {
	return commits(of, "tags")
}

// commits returns the commit of each of what of has, by name.
func commits(of projects.Repository, what string) (map[string]string, error) {
	out, err := gh("api", "repos/"+of.Name+"/"+what, "--paginate", "--jq", `.[] | .name + " " + .commit.sha`)
	if err != nil {
		return nil, err
	}
	at := map[string]string{}
	for line := range strings.Lines(out) {
		if name, commit, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			at[name] = commit
		}
	}
	return at, nil
}
