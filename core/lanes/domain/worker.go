// Package domain holds a project's lane: its workers, each an AI agent in a sandbox that
// builds one thing on its own copy of the project, and what they made.
package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// State is how a worker is.
type State string

const (
	// Working is from the moment it was asked for.
	Working State = "working"
	// Finished says that it ended by itself. What it made may still wait to be brought in.
	Finished State = "finished"
	// Failed says that it could not end its work, as Trouble tells.
	Failed State = "failed"
	// Stopped says that the user ended it.
	Stopped State = "stopped"
	// Asking says that it ended its turn with a question and carries on with the answer, as
	// Report.Question tells. Nothing of it runs meanwhile, so it takes no place from others.
	Asking State = "asking"
)

// Help names what the user can do about a Trouble.
type Help string

const (
	// SignIn says that the agent is not signed in.
	SignIn Help = "sign-in"
	// SetUp says that sandboxes are not ready on this computer.
	SetUp Help = "setup"
	// CarryOn says that the work was cut off and nothing is wrong with it. It goes on from where
	// it was when the user says so.
	CarryOn Help = "carry-on"
)

// Trouble is why something did not work.
type Trouble struct {
	Text string
	Help Help
	// Until is when the plan has room again, if that is what the work waits for and the agent said it.
	Until time.Time
}

func (t Trouble) Error() string { return t.Text }

// UsedUp is the Trouble of work that the limit of the user's plan with agent cut off.
func UsedUp(agent string, until time.Time) Trouble {
	text := "The limit of your " + agent + " plan was reached."
	if until.IsZero() {
		text += " " + agent + " did not say until when."
	}
	return Trouble{Text: text, Help: CarryOn, Until: until}
}

// ErrClosing is why work ends that qbs ends because it closes itself.
var ErrClosing = Trouble{Text: "qbs was closed while this was at work.", Help: CarryOn}

// Worker is one agent and what it was asked, did and made.
type Worker struct {
	// ID is its own among the workers of its lane.
	ID string
	// Item is the backlog item it builds, by its id, and Title what that is called.
	Item, Title string
	// Task is what it is told to do.
	Task string
	// Agent is the name of the agent that it is, and Model the one it was given, or "".
	Agent, Model string
	// Session is what the agent calls its conversation, to carry it on.
	Session string
	// ByChat says that the project's chat has to do with it, and hears of it.
	ByChat bool
	// Unheard is what it was not told yet, and Handed what it was told and did not take yet.
	Unheard, Handed []string
	State           State
	// Waiting says that it is not its turn yet, or that there is no memory free for it.
	Waiting bool
	// Sandbox has its copy while it is at work, and for as long as something there is not saved,
	// whatever failed. No other worker gets it then, and only the user has it cleared.
	Sandbox        string
	Trouble        Trouble
	Started, Ended time.Time
	Steps          []Step
	// From is what it started from.
	From Start
	// Made is the commit with all it changed, or "" when it changed nothing.
	Made    string
	Changes []Change
	Report  Report
	// Brought says where its work is, once the user brought it in.
	Brought Brought
	// Tried says that the chat ran something on its work, which succeeded.
	Tried bool
	// Checked says that the user checked what it could not.
	Checked bool
	// Copy is a folder with its work for the user to look at, or "".
	Copy string
	// Running is the model and effort that its agent said it runs on, and Tokens what it used
	// in all.
	Running Running
	Tokens  Spent
}

// Step is one thing that a worker did or said.
type Step struct {
	At time.Time
	// Said says that Text is the agent's own words, and not what qbs calls a thing it did.
	Said bool
	Text string
}

const (
	mostSteps = 400
	// longestStep keeps a page readable, and a worker that never stops talking small.
	longestStep = 2000
)

// Did adds a step. Of a great many it keeps the latest.
func (w *Worker) Did(step Step) {
	step.Text = Cut(strings.TrimSpace(step.Text), longestStep)
	if step.Text == "" {
		return
	}
	w.Steps = append(w.Steps, step)
	if len(w.Steps) > mostSteps {
		w.Steps = w.Steps[len(w.Steps)-mostSteps:]
	}
}

// Start is what a worker starts from.
type Start struct {
	// Branch is the project's staging branch, or its only one.
	Branch, Commit string
	// Behind says why this may not be the newest, or is "".
	Behind string
}

// Choose sets the commit that a worker starts from, of the branch on this computer and on the
// code server, each "" where it is not: the server's, unless this computer's is further on
// with work that was brought in and not sent yet. It reports whether both went on apart.
func (s *Start) Choose(here, there string, holds func(commit, earlier string) bool, brought func(earlier, commit string) bool) (apart bool) {
	switch {
	case there == "":
		s.Commit = here
	case here == "" || holds(there, here):
		s.Commit = there
	case !holds(here, there):
		return true
	case brought(there, here):
		s.Commit = here
	default:
		s.Commit = there
	}
	return false
}

// ByWorker is in the message of every commit that holds a worker's work.
const ByWorker = "by a worker of qbs ("

// Brought is where a worker's work is in the project.
type Brought struct {
	Branch, Commit string
	// Large counts the large files that it added or changed, which show as pointers in the project's
	// folder.
	Large int
}

// Report is a worker's own, in its words.
type Report struct {
	Summary string
	// Checked is what it built, tested or ran.
	Checked []string
	// Left is what it could not build, test or run, which the user checks.
	Left []string
	// Look is what works but only a person can judge, such as how something looks. It holds
	// nothing up.
	Look []string
	// Limits is what of the project no worker can check in a sandbox, whatever it builds.
	Limits []string
	// Missing is why the project cannot be built in a sandbox at all, or "".
	Missing string
	// Question is what the worker needs answered before it can go on, or "".
	Question string
}

// NoReport stands in for one that a worker did not leave. Nothing is then known to be checked.
func NoReport() Report {
	return Report{Left: []string{"Everything it changed: it left no report of what it built, tested or ran."}}
}

// Finish ends w with its report and what it made, which is "" for nothing. diskFull says that
// its sandbox had no space left at some time.
func (w *Worker) Finish(report Report, made string, changes []Change, diskFull bool) {
	if len(report.Left) == 0 {
		// A worker that met a limit may forget that its own change is behind it. A trial with a
		// real agent did.
		report.Left = slices.Clone(report.Limits)
		if report.Missing != "" {
			report.Left = append(report.Left, "Building the project, which is not possible in a sandbox: "+report.Missing)
		}
	}
	if diskFull {
		report.Left = append(report.Left, "What it says that it checked: its sandbox's disk was full for a while, and some programs do not say so.")
	}
	w.State, w.Report, w.Made, w.Changes = Finished, report, made, changes
	if report.Question != "" {
		// Whoever asked for the worker, its question goes to the chat.
		w.State, w.ByChat = Asking, true
	}
}

// Rescued takes what was saved from the sandbox of w later than it should have been. How w is
// stays as it was.
func (w *Worker) Rescued(report Report, made string, changes []Change) {
	state, byChat := w.State, w.ByChat
	if made != w.Made {
		w.Tried, w.Checked, w.Copy = false, false, "" // they were about other work
	}
	w.Finish(report, made, changes, false)
	w.State, w.ByChat, w.Sandbox = state, byChat, ""
}

// NotSaved says why nothing was saved of what w made last, for its steps.
func NotSaved(why error) Step {
	return Step{At: time.Now(), Text: "What it made last stays in its sandbox, not saved: " + why.Error()}
}

// Held returns the sandboxes of workers that have work in them, each with the id of the worker.
func Held(workers []Worker) map[string]string {
	held := map[string]string{}
	for _, w := range workers {
		if w.Sandbox != "" {
			held[w.Sandbox] = w.ID
		}
	}
	return held
}

// Tell gives w a message of the project's chat. on says whether it is at work. If it is not, it
// carries on from where it was, which again says. The refusal says why it cannot, or is "".
func (w *Worker) Tell(message string, on bool) (again bool, refusal string) {
	message = strings.TrimSpace(message)
	switch {
	case message == "":
		return false, "There is nothing in this message."
	case w.Brought.Commit != "":
		return false, "Its work is in the project already. Start a new worker for what is to change."
	case !on && w.From.Commit == "" && !w.CutOff(): // one that was cut off before it began gets its task
		return false, "It never got to work. Start a new one."
	}
	if w.State == Asking {
		message = "The answer to your question: " + message
	}
	w.Unheard, w.ByChat = append(w.Unheard, message), true
	w.Did(Step{At: time.Now(), Text: "Was told: " + message})
	if !on {
		w.begin()
	}
	return !on, ""
}

func (w *Worker) begin() {
	w.State, w.Trouble, w.Started, w.Ended = Working, Trouble{}, time.Now(), time.Time{}
	w.Tried, w.Checked, w.Copy = false, false, ""
}

// CarryOn has w go on with what it was at when it was stopped, cut off or failed. The refusal says
// why it cannot, or is "".
func (w *Worker) CarryOn(on bool) (refusal string) {
	switch {
	case on:
		return "The worker is at work."
	case w.State == Asking:
		return "The worker waits for an answer to its question."
	case w.Brought.Commit != "":
		return "Its work is in the project already."
	case w.State == Finished:
		return "The worker has finished. Tell the chat what is still to do."
	}
	if w.Session != "" { // otherwise it gets its whole task
		w.Unheard = append(w.Unheard, "You were interrupted before you were done. Look at how far your copy of the project is, then carry on with your task.")
	}
	w.begin()
	w.Did(Step{At: w.Started, Text: "Carries on"})
	return ""
}

// Next takes what w was not told yet, or "".
func (w *Worker) Next() string {
	if len(w.Unheard) == 0 {
		return ""
	}
	told := strings.Join(w.Unheard, "\n\n")
	w.Unheard, w.Handed = nil, append(w.Handed, told)
	return told + "\n\n(This is about your task. When you are done, write " + Reported + " anew, about all of your work.)"
}

// Took says that w began with the first message that it was handed.
func (w *Worker) Took() {
	if len(w.Handed) > 0 {
		w.Handed = w.Handed[1:]
	}
}

// TellAgain has w told once more what it was handed and never got to.
func (w *Worker) TellAgain() { w.Unheard, w.Handed = append(w.Handed, w.Unheard...), nil }

// Lost ends w, whose qbs ended before it did.
func (w *Worker) Lost() {
	w.State, w.Trouble, w.Waiting = Failed, ErrClosing, false
	if n := len(w.Steps); n > 0 && w.Steps[n-1].At.After(w.Started) {
		w.Ended = w.Steps[n-1].At // it is not known better
	}
}

// CanCarryOn reports whether the user can have w, which is not at work, go on.
func (w *Worker) CanCarryOn() bool {
	return w.State != Working && w.State != Finished && w.State != Asking && w.Brought.Commit == ""
}

// CutOff reports whether w was interrupted and is to go on when the user says so.
func (w *Worker) CutOff() bool {
	return w.State == Failed && w.Trouble.Help == CarryOn && w.Brought.Commit == ""
}

// Anothers reports whether another qbs may be at w: it is at work, not here, where on says so,
// and served reports that another one serves its folder.
func (w Worker) Anothers(on bool, served func() bool) bool {
	return w.State == Working && !on && served()
}

// Leave takes w for one that the user stopped, so that nothing waits for it to go on.
func (w *Worker) Leave() { w.State, w.Trouble = Stopped, Trouble{} }

// WaitsForCheck reports whether something is left that only the user can check.
func (w *Worker) WaitsForCheck() bool {
	return w.State != Working && w.State != Asking && w.Made != "" && len(w.Report.Left) > 0 && !w.Checked
}

// Done reports whether nothing is left to do for what w was asked: its work is in the project
// and nothing waits for the user's check.
func (w *Worker) Done() bool { return w.Brought.Commit != "" && !w.WaitsForCheck() }

// BroughtUnchecked reports whether the work of w is in the project and still waits for the
// user's check.
func (w *Worker) BroughtUnchecked() bool { return w.Brought.Commit != "" && w.WaitsForCheck() }

// Latest returns the latest of workers for each item, and each that has none, the newest first.
// workers are a lane's, the oldest first.
func Latest(workers []Worker) []Worker {
	var latest []Worker
	seen := map[string]bool{}
	for i := len(workers) - 1; i >= 0; i-- {
		if item := cmp.Or(workers[i].Item, "worker "+workers[i].ID); !seen[item] {
			seen[item], latest = true, append(latest, workers[i])
		}
	}
	return latest
}

const (
	// news is how long a worker that ended still matters by itself, a weekend included.
	news = 3 * 24 * time.Hour
	// mostNews keeps a lane short.
	mostNews = 3
)

// Current returns those of workers that matter at now: all that are at work, then all that wait
// for an answer, all that were cut off, then all that wait for the user's check, then the few that ended last.
func Current(workers []Worker, now time.Time) []Worker {
	var working, asking, cutOff, waiting, ended []Worker
	for _, w := range Latest(workers) {
		switch {
		case w.State == Working:
			working = append(working, w)
		case w.State == Asking:
			asking = append(asking, w)
		case w.CutOff():
			cutOff = append(cutOff, w)
		case w.WaitsForCheck():
			waiting = append(waiting, w)
		case now.Sub(w.lastAt()) < news:
			ended = append(ended, w)
		}
	}
	slices.SortStableFunc(ended, func(a, b Worker) int { return b.lastAt().Compare(a.lastAt()) })
	return slices.Concat(working, asking, cutOff, waiting, ended[:min(len(ended), mostNews)])
}

// lastAt is when w was last at work, as far as qbs knows.
func (w *Worker) lastAt() time.Time {
	if w.Ended.Before(w.Started) { // qbs was closed while it was at work
		return w.Started
	}
	return w.Ended
}

// TakenOver says why nothing more is done with w, or "": a newer one of workers, which are its
// lane's, the oldest first, builds the same item. Otherwise the item could be done with that one's
// work while w's still waits for the user's check.
func (w *Worker) TakenOver(workers []Worker) string {
	for i := len(workers) - 1; i >= 0 && w.Item != "" && workers[i].ID != w.ID; i-- {
		if workers[i].Item == w.Item {
			return "Worker " + workers[i].ID + " took this item over since. Go on with that one."
		}
	}
	return ""
}

// Refusal says why the work of w cannot be brought in, or "".
func (w *Worker) Refusal() string {
	switch {
	case w.State == Working:
		return "The worker is not finished yet."
	case w.State == Asking:
		return "The worker waits for an answer to its question. Answer it, or stop the worker first."
	case w.Brought.Commit != "":
		return "This is in the project already."
	case w.Sandbox != "":
		// What comes out of there later would look as if it were in the project too.
		return "What it made last is not saved yet. Press Carry on, which saves it first."
	case w.Made == "":
		return "The worker changed nothing."
	}
	return ""
}

// ChatRefusal says why the chat may not bring in the work of w, or "". It may less than the
// user, since what a worker wrote can mislead it.
func (w *Worker) ChatRefusal() string {
	switch refusal := w.Refusal(); {
	case refusal != "":
		return refusal
	case slices.ContainsFunc(w.Changes, Change.StartsPrograms):
		file := w.Changes[slices.IndexFunc(w.Changes, Change.StartsPrograms)]
		return "It changes " + named(file.Path) + ", a file that can start programs on the user's computer by itself. Only the user can bring this work in, with the button on the worker's page."
	case w.State != Finished:
		return "It did not end its work. Tell it to go on, start another one, or leave it to the user."
	case !w.Tried:
		return "Nobody checked it yet. Run something on its work first, which has to succeed."
	}
	return ""
}

// Message is what the project's history says about the work of w.
func (w *Worker) Message() string {
	title := strings.Join(strings.Fields(w.Title), " ")
	number := Number(w.Item)
	if number == "" {
		return fmt.Sprintf("%s\n\nBuilt "+ByWorker+"%s).\n", title, w.Agent)
	}
	return fmt.Sprintf("%s\n\nBacklog %s, built "+ByWorker+"%s).\n", title, number, w.Agent)
}

// Cut shortens text to at most most characters.
func Cut(text string, most int) string {
	if letters := []rune(text); len(letters) > most {
		return string(letters[:most-1]) + "…"
	}
	return text
}
