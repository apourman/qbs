// Package domain holds what makes a new project: what the user says about it,
// its folder name, what refuses it, and its first work.
package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// FirstCommit is the subject of the commit a project starts with. The
// new-project skill starts one with the same.
const FirstCommit = "chore: start the project"

// NewProject is what the user asks for.
type NewProject struct {
	Name string
	// About says what it is, in a sentence or a few.
	About string
	// BuiltWith names its languages, or is "" to let an agent suggest them.
	BuiltWith string
	// First are the first things it should do.
	First []string
	// Code is where its code lives.
	Code CodeHome
	// Copy keeps a private copy on GitHub of code that lives on the user's server.
	Copy bool
	// SaveOnline lets the automatic save send its notes to GitHub.
	SaveOnline bool
	// SaveOnlineNotOffered says that there was no backup to send them, so the user was
	// never asked.
	SaveOnlineNotOffered bool
}

// Tidy returns p without stray spaces and empty lines, without a copy of code that does
// not live on a server, and without sending online notes the user was not asked about.
func Tidy(p NewProject) NewProject {
	line := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	var first []string
	for _, task := range p.First {
		if task = line(task); task != "" {
			first = append(first, task)
		}
	}
	p.Name, p.BuiltWith, p.First = line(p.Name), line(p.BuiltWith), first
	p.About = strings.TrimSpace(p.About)
	p.Copy = p.Copy && (p.Code == OnServer || p.Code == WithQbs)
	p.SaveOnline = p.SaveOnline && !p.SaveOnlineNotOffered
	return p
}

// AllowWorkflows is the command with which a user who signed in to GitHub without qbs lets
// that sign-in send workflow files, which GitHub otherwise refuses.
const AllowWorkflows = "gh auth refresh --hostname github.com --scopes workflow"

const longestSlug = 60

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slug returns the name of p's folder and repositories, such as recipe-box, or
// "" when its name has no letter or number to make one of.
func (p NewProject) Slug() string {
	slug := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(p.Name), "-"), "-")
	if len(slug) > longestSlug {
		slug = strings.TrimRight(slug[:longestSlug], "-")
	}
	return slug
}

// Hosts says which hosts p puts something on: its code, or a copy of it.
func (p NewProject) Hosts() (forgejo, github bool) {
	return p.Code == OnServer, p.Code == OnGitHub || p.Copy
}

// CodeAt says where code whose origin is at address lives, or "" without one.
func CodeAt(address string) CodeHome {
	switch {
	case address == "":
		return ""
	case strings.Contains(address, "github.com"):
		return OnGitHub
	}
	return OnServer
}

// Found is what this computer already has under a project's name.
type Found struct {
	// Folder is the name of a code folder like it, whose capitals may differ,
	// or "".
	Folder string
	// Commits are the subjects of that folder's latest commits, two at most.
	Commits []string
	// Code is where that folder's code goes already, or "".
	Code CodeHome
	// Notes says whether a home of that name in the notes folder, or in one the user may
	// have moved from, holds anything but its card.
	Notes bool
	// Others says that its card there names the code of another project.
	Others bool
}

// started reports whether Folder is from an unfinished run for slug: all it has
// is the commit a project starts with.
func (f Found) started(slug string) bool {
	return f.Folder == slug && len(f.Commits) == 1 && f.Commits[0] == FirstCommit
}

// Refusal says why p cannot be made on a computer that has found, or "" when it
// can.
func (p NewProject) Refusal(found Found) string {
	switch slug := p.Slug(); {
	case slug == "":
		return "Give it a name with at least one letter from a to z, or a number."
	case p.About == "":
		return "Say what it is, in a sentence or two."
	case p.Code.Refusal() != "":
		return p.Code.Refusal()
	case found.Others:
		return notesInUse(slug)
	// A server that got the code first may keep a copy on GitHub, and would overwrite
	// there what the project does later.
	case found.started(slug) && found.Code != "" && p.Code != found.Code:
		return fmt.Sprintf("An earlier try already chose another place for the code of %s. Choose that place again, or another name.", slug)
	case found.started(slug):
		return ""
	case found.Folder != "":
		return fmt.Sprintf("There is already a project called %s. Choose another name.", found.Folder)
	case found.Notes:
		return notesInUse(slug)
	}
	return ""
}

func notesInUse(slug string) string {
	return fmt.Sprintf("Your notes already have a folder called %s. Choose another name.", slug)
}

// Beside is a note folder, or a link to one, beside the code of a project that was only
// started.
type Beside struct {
	Path string
	// OwnHome says that it is the folder of that kind in the project's own home, by a link.
	OwnHome bool
	// Empty says that it is a folder, and no link, without a file in it or below.
	Empty bool
}

// Useless reports whether one of folders holds notes, which keeps the project's notes
// beside its code. Otherwise it returns the paths of all, which hold nothing of their own.
func Useless(folders []Beside) (paths []string, kept bool) {
	for _, folder := range folders {
		if !folder.OwnHome && !folder.Empty {
			return nil, true
		}
		paths = append(paths, folder.Path)
	}
	return paths, false
}

// Work is one thing to do in a new project.
type Work struct {
	Title string
	Kind  string
	Text  string
	// Source says who asked for it.
	Source string
	// Waits says that it cannot start before the first is done.
	Waits bool
}

// FirstWork returns what to do in p: first setting up its code, which every
// other task waits for, and then its tasks. No two have the same title. withQbs says that
// its code is in the Forgejo that comes with qbs.
func (p NewProject) FirstWork(withQbs bool) []Work {
	with := p.BuiltWith
	if with == "" {
		with = "not chosen yet. Suggest what fits and why, and ask before building on it"
	}
	// A worker builds the first item too, so it names no skill that a worker lacks and does
	// not say how to ship.
	steps := []string{"Run the `project-structure` skill in New mode. The other items in this backlog are its first features."}
	switch {
	case withQbs:
		steps = append(steps, "Add no workflow file: the Forgejo that comes with qbs runs none, so nothing checks a push.")
	case p.Code == OnServer:
		steps = append(steps, checkWorkflow(".forgejo", "docker"))
	case p.Code == OnGitHub:
		steps = append(steps, checkWorkflow(".github", "ubuntu-latest")+" If GitHub refuses the file, the user's sign-in may not send workflow files yet. They allow it by running `"+AllowWorkflows+"` in a terminal.")
	default:
		steps = append(steps, "Commit it. The project's code is only on this computer, so there is nowhere to ship it to yet.")
	}
	text := "qbs made this project's folders, its repositories and these items. What is left to set up needs judgement.\n\n" +
		"**What it is:** " + p.About + "\n\n**Built with:** " + with + ".\n\n"
	for i, step := range steps {
		text += fmt.Sprintf("%d. %s\n", i+1, step)
	}
	work := []Work{{Title: "Set up the code structure and checks", Kind: "chore", Source: "qbs, when the project was made", Text: text + "\nDone when the structure check and the tests pass."}}
	seen := map[string]bool{work[0].Title: true}
	for _, task := range p.First {
		if !seen[task] {
			seen[task] = true
			work = append(work, Work{Title: task, Kind: "feature", Source: "user, when the project was made", Waits: true})
		}
	}
	return work
}

// checkWorkflow asks for the workflow in folder that runs the tests, on a runner labelled runsOn.
func checkWorkflow(folder, runsOn string) string {
	return "Add `" + folder + "/workflows/check.yml`, so the tests run on every push: one job, started `on: [push, pull_request]`, with `runs-on: " + runsOn +
		"`, that checks out the code with `actions/checkout@v4`, sets up any toolchain that the runner lacks, and runs the project's tests and `sh tools/check-structure.sh`."
}
