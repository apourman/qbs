package domain

import (
	"maps"
	"slices"
	"strings"
	"unicode"
)

// What a worker's sandbox has beside the project's code.
const (
	// Notes is where the project's notes are inside. It is where qbs looks for those of a project
	// in Copy, so the qbs inside finds them as it does on any computer.
	Notes = Home + "/qbs-notes/project"
	// Kit has the skills, the instructions and qbs itself. It can only be read.
	Kit = "/qbs-kit"
	// Desk is where the qbs inside leaves what it asks of the one on this computer.
	Desk = Home + "/.qbs-desk"
)

// Unfit are the packaged skills that no worker gets, each with the reason.
var Unfit = map[string]string{
	"backlog-dispatch":              "It starts sessions of the Claude app on the user's computer and leads them.",
	"backlog-session":               "It ships its work to the code server. A worker leaves that to qbs, which takes what it changed.",
	"concept-artist":                "It needs a program that makes pictures or the user's browser, and the user's word on each picture.",
	"grilling":                      "It asks the user one question after another, and a worker has to end its turn for each.",
	"handoff":                       "It leaves its page in the computer's folder for temporary files. A worker's report does that work.",
	"improve-codebase-architecture": "It opens a page on the user's screen and has them choose, one question after another.",
	"new-project":                   "It makes folders on the user's computer and a repository on the code server.",
	"ship-staged":                   "It pushes and merges on the code server, where a worker is not signed in.",
	"triage":                        "It changes issues on the code server and decides on items, which is the user's part.",
}

// Guide is what a worker is told beside the user's own instructions, which were written for the
// user's computer.
func Guide() string {
	var missing strings.Builder
	for _, name := range slices.Sorted(maps.Keys(Unfit)) {
		missing.WriteString("- `" + name + "`: " + Unfit[name] + "\n")
	}
	return `# In a worker's sandbox

You are in a sandbox of qbs, not on the user's computer. Where another instruction or a skill says otherwise, this counts.

- **Nobody is there to ask.** Where a skill has you ask or confirm, choose what is sensible and say so in your report. Only a decision that is really the user's is asked, with ` + "`question`" + ` in your report, as your task says.
- **Run no other AI agent** that is installed here, such as opencode or codex. It would send the project to others, which only the user decides.
- **Do not push, branch or open a pull request.** qbs takes the files as they are when you end. Where a skill compares commits, such as a review, commit on the branch you are on. Your work began at ` + "`refs/qbs/start`" + `.
- **Large files that Git LFS keeps** are in the project as themselves, and qbs takes those that you add or change. One that is a text of three lines is not on the user's computer, and Git LFS cannot fetch it here. Leave it so, and never write such a text yourself: nobody would have the file.
- **The project's notes** are where ` + "`qbs notes specs`, `qbs notes research`, `qbs notes artifacts` and `qbs notes backlog`" + ` say. They are the user's own, and others may write in them now. Read what your task touches. Change or delete only what it needs.
- **The backlog can only be read**, so change it with qbs, run in the project's folder:
  - ` + "`qbs backlog new \"<title>\"`" + ` logs an item, and prints its file.
  - ` + "`qbs backlog write <number> <file>`" + ` puts the text of that file, front matter included, in the place of an item's. It takes the item that you build and those that you logged. This is how you fill in a new one: write its whole text to a file of your own first.
  - ` + "`qbs backlog add <number> <file>`" + ` puts text at the end of any item.
  - A picture for an item goes to the artifacts. Name it there by its path, such as artifacts/crane/lift.png.
  - The status of an item is qbs's and the user's to change. A new one is open.
- **The skills and instructions** in ` + Kit + ` can only be read.

These skills are not here:

` + missing.String()
}

// Given is what a sandbox got of a project beside its code.
type Given struct {
	// Memory is the folder inside for what an agent remembers about the project, or "".
	Memory string
	// Backlog says that it can read the backlog, and so may ask for changes.
	Backlog bool
	// Lacks says for the user what it should have had and has not, and why.
	Lacks []string
}

// Repository reports whether a folder or file called name could be the repository of what it is
// in, or the HEAD that makes its folder one, on any system. Git on this computer would do as its
// settings say, so a worker may make none.
func Repository(name string) bool {
	// Some file systems leave out letters that nobody sees, and Windows dots and spaces at the end.
	seen := strings.ToLower(strings.TrimRight(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name), ". "))
	return seen == ".git" || seen == "head" || strings.HasPrefix(seen, "git~")
}
