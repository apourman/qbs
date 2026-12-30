package data

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"strings"
	"time"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Saved notes go to one private repository, with a branch for each project
// (docs/adr/0008-saving-notes.md).

const aboutNotes = "Your notes, saved by qbs. Each branch has those of one project."

// sending is how long a parcel may take. The first one has all notes of a project.
const sending = 15 * time.Minute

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
	return login.Address, onThisComputer(login.Address), err
}

func onThisComputer(address string) bool {
	at, err := url.Parse(address)
	if err != nil {
		return false
	}
	ip := net.ParseIP(at.Hostname())
	return at.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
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

// Send asks Forgejo whether the repository is private and passes nothing on, and then sends
// the parcel.
func (n NotesInForgejo) Send(name string, parcel shared.Parcel) error {
	login, err := n.login()
	if err != nil {
		return notSent(err)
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
	env, clean := signing(login, name)
	err = deliver(parcel, name, "Forgejo", direct(login.Address)+"/"+name+".git", env)
	if err != nil {
		var not shared.NotSent
		if errors.As(err, &not) {
			not.Says = clean.Replace(not.Says)
			return not
		}
	}
	return err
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

// Send asks GitHub whether the repository is private, and then sends the parcel.
func (n NotesOnGitHub) Send(name string, parcel shared.Parcel) error {
	if at, _, err := n.Where(); err != nil || at == "" {
		return notSent(errors.Join(err, notConnected))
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
	return deliver(parcel, name, "GitHub", found.Address, ghEnv, "credential.helper=", "credential."+web+".helper=", "credential."+web+".helper="+signedIn)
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

// deliver sends a parcel to its branch at address. What is there stays: Git adds to a branch,
// and refuses when it holds something that qbs did not send. Settings are what Git needs to
// know to sign in.
func deliver(parcel shared.Parcel, name, called, address string, env []string, settings ...string) error {
	ctx, cancel := context.WithTimeoutCause(context.Background(), sending, noReply(called+" did not take the notes in time."))
	defer cancel()
	// The repository is qbs's own, and no hook or rule of the user's may touch what is sent.
	env = append([]string{"GIT_TERMINAL_PROMPT=0", "GIT_DIR=" + parcel.Dir}, env...)
	var with []string
	for _, setting := range append(settings, "core.hooksPath=/dev/null", "http.followRedirects=false", "push.gpgSign=false", "push.followTags=false",
		// The user may have Git use another address. The longest rule wins.
		"url."+address+".insteadOf="+address, "url."+address+".pushInsteadOf="+address) {
		with = append(with, "-c", setting)
	}
	run := func(args ...string) (string, error) {
		return runUntil(ctx, io.Discard, "", env, "git", append(append([]string{}, with...), args...)...)
	}
	fails := func(err error) error {
		said := err.Error()
		if quiet := noReply(""); errors.As(err, &quiet) || strings.Contains(said, "unable to access") && !strings.Contains(said, "returned error") {
			return shared.NotSent{Why: shared.NoAnswer, Says: called + " does not answer."}
		}
		return shared.NotSent{Why: shared.OtherReason, Says: called + " did not take the notes. Git says: " + strings.TrimPrefix(said, "git: ")}
	}
	branch := "refs/heads/" + parcel.Branch
	there, err := run("ls-remote", address, branch)
	if err != nil {
		return fails(err)
	}
	tip, _, _ := strings.Cut(there, "\t")
	on := "in " + called
	if address == web+"/"+name+".git" {
		on = "on " + called
	}
	changed := shared.NotSent{Why: shared.BranchChanged, Says: fmt.Sprintf("Something else changed the branch %s of %s %s, so qbs leaves it as it is and saves nothing there.", parcel.Branch, name, on)}
	switch {
	case tip == parcel.Commit:
		return nil
	case tip == "" && parcel.Last != "":
		return shared.NotSent{Why: shared.BranchGone, Says: fmt.Sprintf("The branch %s of %s %s was deleted, so qbs saves nothing there.", parcel.Branch, name, on)}
	case tip != "":
		// Git fails too when it never saw that commit, which then came from somebody else.
		if _, err := run("merge-base", "--is-ancestor", tip, parcel.Commit); err != nil {
			return changed
		}
	}
	_, err = run("push", "--quiet", "--no-verify", address, parcel.Commit+":"+branch)
	if err != nil && (strings.Contains(err.Error(), "[rejected]") || strings.Contains(err.Error(), "non-fast-forward")) {
		return changed
	}
	if err != nil {
		return fails(err)
	}
	return nil
}
