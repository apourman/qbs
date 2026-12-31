package data

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Saved notes go to one private repository, with a branch for each project
// (docs/adr/0008-saving-notes.md).

const aboutNotes = "Your notes, saved by qbs. Each branch has those of one project."

// NotesInForgejo saves notes in the Forgejo that is connected.
type NotesInForgejo struct{ Forgejo }

// Where returns its address, or "" when none is connected, and whether it is on this computer.
func (n NotesInForgejo) Where() (string, bool, error) {
	login, err := n.login()
	quiet, absent := noReply(""), projects.NotConnected("")
	if errors.As(err, &quiet) { // it is connected all the same
		login.Address, err = n.address()
	} else if errors.As(err, &absent) {
		return "", false, nil
	}
	if login.Address == "" { // whatever is wrong with the key, it is that one
		login.Address, _ = n.address()
	}
	return login.Address, login.OnThisComputer(), err
}

// Make makes the user's private repository called name, unless it is there.
func (n NotesInForgejo) Make(name string) (string, bool, error) {
	return makeForNotes(n.Forgejo, name, "Forgejo")
}

func makeForNotes(host interface {
	Repository(slug string) (projects.Repository, error)
	Create(slug, about string) (projects.Repository, error)
}, name, called string) (string, bool, error) {
	found, err := host.Repository(name)
	made := errors.Is(err, fs.ErrNotExist)
	if made {
		found, err = host.Create(name, aboutNotes)
	}
	if err != nil {
		return "", false, notSent(err)
	}
	if !found.Private {
		return "", false, others(called, found.Name)
	}
	return found.Name, made, nil
}

// signedIn returns the way to the repository name of the Forgejo at server.
func (n NotesInForgejo) signedIn(server, name string) (projects.Login, way, error) {
	login, err := n.login()
	if err != nil {
		return login, way{}, notSent(err)
	}
	if login.Address != server {
		return login, way{}, shared.NotSent{Why: shared.OtherReason, Says: "Another Forgejo was connected meanwhile."}
	}
	env, clean := signing(login, name)
	return login, way{name: name, on: "in Forgejo", called: "Forgejo", address: direct(login.Address) + "/" + name + ".git", env: env, clean: clean}, nil
}

// Tip returns the latest commit of the parcel's branch, or "".
func (n NotesInForgejo) Tip(ctx context.Context, name string, parcel shared.Parcel) (string, error) {
	login, to, err := n.signedIn(parcel.Server, name)
	if err != nil {
		return "", err
	}
	tip, err := to.tip(ctx, parcel)
	// Git does not say that the repository is gone, and BeginSavingAgainUseCase goes by that.
	if err != nil && errors.Is(ask(login, "GET", "/repos/"+name, nil, &repository{}), fs.ErrNotExist) {
		return "", gone("Forgejo", name)
	}
	return tip, err
}

// Send asks Forgejo whether the repository is private and passes nothing on, and then sends
// the parcel.
func (n NotesInForgejo) Send(ctx context.Context, name string, parcel shared.Parcel) error {
	login, to, err := n.signedIn(parcel.Server, name)
	if err != nil {
		return err
	}
	var found repository
	if err := ask(login, "GET", "/repos/"+name, nil, &found); errors.Is(err, fs.ErrNotExist) {
		return gone("Forgejo", name)
	} else if err != nil {
		return notSent(err)
	}
	if !found.Private || !strings.EqualFold(found.FullName, name) {
		return others("Forgejo", name)
	}
	// Forgejo would send them on, to where qbs does not know who can see them.
	var mirrors []mirror
	if err := ask(login, "GET", "/repos/"+name+"/push_mirrors", nil, &mirrors); err != nil && !strings.Contains(err.Error(), "Mirror feature is disabled") {
		return notSent(err)
	}
	if len(mirrors) > 0 {
		return shared.NotSent{Why: shared.NotPrivate, Says: fmt.Sprintf("The repository %s in Forgejo sends a copy of what it gets to somewhere else, so qbs saves no notes there. Remove its push mirror in Forgejo.", name)}
	}
	return to.deliver(ctx, parcel)
}

// NotesOnGitHub saves notes in the user's GitHub account.
type NotesOnGitHub struct{ GitHub }

// Where returns GitHub's address, or "" when qbs may not use it. It asks GitHub nothing.
func (n NotesOnGitHub) Where() (string, bool, error) {
	settings, err := n.Settings.Settings()
	if err != nil || settings.NoGitHub || installed() != nil {
		return "", false, err
	}
	return web, false, nil
}

// Make makes the user's private repository called name, unless it is there.
func (n NotesOnGitHub) Make(name string) (string, bool, error) {
	return makeForNotes(n.GitHub, name, "GitHub")
}

func (n NotesOnGitHub) way(name string) (way, error) {
	at, _, err := n.Where()
	if err != nil || at == "" {
		return way{}, notSent(errors.Join(err, notConnected))
	}
	return way{name: name, on: "on GitHub", called: "GitHub", address: web + "/" + name + ".git", env: ghEnv,
		settings: []string{"credential.helper=", "credential." + web + ".helper=", "credential." + web + ".helper=" + signedIn}, clean: strings.NewReplacer()}, nil
}

// Tip returns the latest commit of the parcel's branch, or "".
func (n NotesOnGitHub) Tip(ctx context.Context, name string, parcel shared.Parcel) (string, error) {
	to, err := n.way(name)
	if err != nil {
		return "", err
	}
	tip, err := to.tip(ctx, parcel)
	if err != nil {
		if _, missing := view(name); errors.Is(missing, fs.ErrNotExist) {
			return "", gone("GitHub", name)
		}
	}
	return tip, err
}

// Send asks GitHub whether the repository is private, and then sends the parcel.
func (n NotesOnGitHub) Send(ctx context.Context, name string, parcel shared.Parcel) error {
	to, err := n.way(name)
	if err != nil {
		return err
	}
	found, err := view(name)
	if errors.Is(err, fs.ErrNotExist) {
		return gone("GitHub", name)
	}
	if err != nil {
		return notSent(err)
	}
	if !found.Private {
		return others("GitHub", name)
	}
	return to.deliver(ctx, parcel)
}

// Find returns the whole name of the user's repository called name.
func (n NotesInForgejo) Find(name string) (string, error) {
	found, err := n.Repository(name)
	return found.Name, err
}

// Branches returns every branch of the repository name.
func (n NotesInForgejo) Branches(ctx context.Context, server, name string) ([]shared.SavedBranch, error) {
	_, from, err := n.signedIn(server, name)
	if err != nil {
		return nil, err
	}
	return from.branches(ctx)
}

// Bring gets a branch into the repository at dir.
func (n NotesInForgejo) Bring(ctx context.Context, server, name, branch, dir string) (string, error) {
	_, from, err := n.signedIn(server, name)
	if err != nil {
		return "", err
	}
	return from.bring(ctx, branch, dir)
}

// Find returns the whole name of the user's repository called name.
func (n NotesOnGitHub) Find(name string) (string, error) {
	found, err := n.Repository(name)
	return found.Name, err
}

// Branches returns every branch of the repository name.
func (n NotesOnGitHub) Branches(ctx context.Context, _, name string) ([]shared.SavedBranch, error) {
	from, err := n.way(name)
	if err != nil {
		return nil, err
	}
	return from.branches(ctx)
}

// Bring gets a branch into the repository at dir.
func (n NotesOnGitHub) Bring(ctx context.Context, _, name, branch, dir string) (string, error) {
	from, err := n.way(name)
	if err != nil {
		return "", err
	}
	return from.bring(ctx, branch, dir)
}

func gone(called, name string) error {
	return shared.NotSent{Why: shared.RepositoryGone, Says: fmt.Sprintf("%s has no repository %s any more, or this sign-in cannot see it.", called, name)}
}

func others(called, name string) error {
	return shared.NotSent{Why: shared.NotPrivate, Says: fmt.Sprintf("%s does not say that the repository %s is private, so qbs sends no notes there. Make it private.", called, name)}
}

// notSent says why, for what a host answers before anything is sent.
func notSent(err error) error {
	why, quiet := shared.OtherReason, noReply("")
	if errors.As(err, &quiet) {
		why = shared.NoAnswer
	}
	return shared.NotSent{Why: why, Says: err.Error()}
}

// way is how Git reaches a repository for notes, and signs in there.
type way struct {
	// name is that of the repository, called that of the server, and on says where that is.
	name, called, on, address string
	env, settings             []string
	// clean takes a token out of what Git says.
	clean *strings.Replacer
}

// git runs Git for this address alone. No hook or rule of the user's may touch what is sent.
func (w way) git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, sending, noReply(w.called+" did not take the notes in time."))
	defer cancel()
	// Without the repository, that of the folder qbs was started in would have a say.
	env := append([]string{"GIT_TERMINAL_PROMPT=0", "GIT_DIR=" + dir}, w.env...)
	var with []string
	for _, setting := range append(slices.Clone(w.settings), "core.hooksPath=/dev/null", "http.followRedirects=false", "push.gpgSign=false", "push.followTags=false",
		// The user may have Git use another address. The longest rule wins.
		"url."+w.address+".insteadOf="+w.address, "url."+w.address+".pushInsteadOf="+w.address) {
		with = append(with, "-c", setting)
	}
	return runUntil(ctx, io.Discard, "", env, "git", append(with, args...)...)
}

// fails says why the server did not do what Git asked for.
func (w way) fails(err error) error {
	said := err.Error()
	if quiet := noReply(""); errors.As(err, &quiet) || strings.Contains(said, "unable to access") && !strings.Contains(said, "returned error") {
		return shared.NotSent{Why: shared.NoAnswer, Says: w.called + " does not answer."}
	}
	return shared.NotSent{Why: shared.OtherReason, Says: w.called + " did not take the notes. Git says: " + w.clean.Replace(strings.TrimPrefix(said, "git: "))}
}

func (w way) tip(ctx context.Context, parcel shared.Parcel) (string, error) {
	there, err := w.git(ctx, parcel.Dir, "ls-remote", w.address, "refs/heads/"+parcel.Branch)
	if err != nil {
		return "", w.fails(err)
	}
	tip, _, _ := strings.Cut(there, "\t")
	return tip, nil
}

// branches gets the last commit of each branch, and no files where the server can leave them out,
// since only a commit says when it was made.
func (w way) branches(ctx context.Context) ([]shared.SavedBranch, error) {
	dir, err := os.MkdirTemp("", "qbs-back-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if _, err := w.git(ctx, dir, "init", "--quiet", "--bare", "--template="); err != nil {
		return nil, err
	}
	if _, err := w.git(ctx, dir, "fetch", "--quiet", "--depth=1", "--filter=tree:0", "--no-tags", w.address, "+refs/heads/*:refs/heads/*"); err != nil {
		return nil, w.unread(err)
	}
	said, err := w.git(ctx, dir, "for-each-ref", "--format=%(objectname) %(committerdate:unix) %(refname:lstrip=2)", "refs/heads")
	var all []shared.SavedBranch
	for line := range strings.Lines(said) {
		if parts := strings.SplitN(strings.TrimSpace(line), " ", 3); len(parts) == 3 {
			seconds, _ := strconv.ParseInt(parts[1], 10, 64)
			all = append(all, shared.SavedBranch{Name: parts[2], Commit: parts[0], At: time.Unix(seconds, 0)})
		}
	}
	return all, err
}

// back is where bring puts what it gets.
const back = "refs/qbs/back"

// bring gets all of branch into the repository at dir. Git looks through it, since somebody else
// can have changed it.
func (w way) bring(ctx context.Context, branch, dir string) (string, error) {
	if _, err := w.git(ctx, dir, "-c", "fetch.fsckObjects=true", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
		"fetch", "--quiet", "--no-tags", "--no-write-fetch-head", w.address, "+refs/heads/"+branch+":"+back); err != nil {
		return "", w.unread(err)
	}
	return w.git(ctx, dir, "rev-parse", "--verify", back)
}

// unread says why the notes were not brought back.
func (w way) unread(err error) error {
	said := err.Error()
	if quiet := noReply(""); errors.As(err, &quiet) || strings.Contains(said, "unable to access") && !strings.Contains(said, "returned error") {
		return errors.New(w.called + " does not answer.")
	}
	return errors.New(w.called + " did not give the notes. Git says: " + w.clean.Replace(strings.TrimPrefix(said, "git: ")))
}

// deliver sends a parcel to its branch. What is there stays: Git adds to a branch, and refuses
// when it holds something that qbs did not send.
func (w way) deliver(ctx context.Context, parcel shared.Parcel) error {
	tip, err := w.tip(ctx, parcel)
	if err != nil {
		return err
	}
	changed := shared.NotSent{Why: shared.BranchChanged, Says: fmt.Sprintf("Something else changed the branch %s of %s %s, so qbs leaves it as it is and saves nothing there.", parcel.Branch, w.name, w.on)}
	switch {
	case tip == "" && parcel.Last != "":
		return shared.NotSent{Why: shared.BranchGone, Says: fmt.Sprintf("The branch %s of %s %s was deleted, so qbs saves nothing there.", parcel.Branch, w.name, w.on)}
	case tip != parcel.Last:
		return changed
	}
	_, err = w.git(ctx, parcel.Dir, "push", "--quiet", "--no-verify", w.address, parcel.Commit+":refs/heads/"+parcel.Branch)
	switch {
	case err == nil:
		return nil
	case strings.Contains(err.Error(), "[rejected]"), strings.Contains(err.Error(), "non-fast-forward"):
		return changed
	}
	return w.fails(err)
}
