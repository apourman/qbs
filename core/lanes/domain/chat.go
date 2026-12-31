package domain

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// EntryKind is what an entry of a chat is.
type EntryKind string

const (
	FromUser EntryKind = "user"
	FromChat EntryKind = "chat"
	// Noted says what happened, in qbs's words.
	Noted EntryKind = "note"
	// Asked is a question for the user, with choices.
	Asked EntryKind = "question"
	// ToCheck lists what no worker could check of work that is in the project. qbs adds it, so
	// that the user sees it whatever the chat says.
	ToCheck EntryKind = "check"
	// WentWrong says why the chat did not answer.
	WentWrong EntryKind = "trouble"
)

// Entry is one thing in a chat. It never changes.
type Entry struct {
	// N counts from 1.
	N    int
	At   time.Time
	Kind EntryKind
	Text string
	// List has the choices of a question, or what is left to check.
	List []string
	// Worker is whose work there is to check.
	Worker string
}

// Chat is the conversation of a project with its user. An AI plans the work in it, gives it to
// workers and brings it in.
type Chat struct {
	// Session is what the agent calls the conversation, to carry it on.
	Session string
	Entries []Entry
	// Question is the number of the one that waits for the user, or 0.
	Question int
	// Unheard is what the agent was not told yet, and Handed what it was told and did not take yet.
	Unheard, Handed []string
	// Answering says that it took a message and is not done with it.
	Answering bool
	// Trouble is why the chat does not go on.
	Trouble Trouble
	// Chosen is the model and effort that the user chose, and Running what it really ran on
	// when the agent was asked last.
	Chosen  Choice
	Running Running
	// List is what it works through.
	List List
}

const (
	mostEntries = 2000
	longestSaid = 100_000
	// longestChoice fits a button.
	longestChoice = 120
)

// add keeps the latest entries of a great many.
func (c *Chat) add(entry Entry) {
	entry.N, entry.At = 1, time.Now()
	if len(c.Entries) > 0 {
		entry.N = c.Entries[len(c.Entries)-1].N + 1
	}
	c.Entries = append(c.Entries, entry)
	c.Entries = c.Entries[max(0, len(c.Entries)-mostEntries):]
}

// Say adds what the user says. question is the number of the one that it answers, or 0. The
// refusal says why it was not taken, or is "".
func (c *Chat) Say(text string, question int) (refusal string) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return "There is nothing in this message."
	case len(text) > longestSaid:
		return "This message is too long. Put it in a note or in a file of the project."
	case question != 0 && question != c.Question:
		return "This question was answered already."
	}
	c.add(Entry{Kind: FromUser, Text: text})
	c.Question = 0
	// Only qbs writes events.
	c.Unheard = append(c.Unheard, strings.ReplaceAll(text, "<"+event, "&lt;"+event))
	return ""
}

// Answer adds what the agent says to the user.
func (c *Chat) Answer(text string) {
	if text = strings.TrimSpace(text); text != "" {
		c.add(Entry{Kind: FromChat, Text: Cut(text, longestSaid)})
	}
}

// Ask puts a question to the user.
func (c *Chat) Ask(question string, choices []string) (refusal string) {
	question = strings.TrimSpace(question)
	var clean []string
	for _, choice := range choices {
		if choice = strings.Join(strings.Fields(choice), " "); choice != "" && !slices.Contains(clean, choice) {
			clean = append(clean, choice)
		}
	}
	switch {
	case c.Question != 0:
		return "A question waits for the user already. Ask one at a time."
	case question == "" || len(clean) < 2 || len(clean) > 4:
		return "Ask one question with two to four different choices."
	case slices.ContainsFunc(clean, func(choice string) bool { return len([]rune(choice)) > longestChoice }):
		return fmt.Sprintf("Make each choice shorter than %d characters.", longestChoice)
	}
	c.add(Entry{Kind: Asked, Text: question, List: clean})
	c.Question = c.Entries[len(c.Entries)-1].N
	return ""
}

// Note says what happened.
func (c *Chat) Note(text string) { c.add(Entry{Kind: Noted, Text: Cut(strings.TrimSpace(text), 500)}) }

// Stopped says why the agent did not answer.
func (c *Chat) Stopped(why string) {
	why = Cut(strings.TrimSpace(why), 1000)
	if n := len(c.Entries); n > 0 && c.Entries[n-1].Kind == FromChat && c.Entries[n-1].Text == why {
		return // Claude says some errors in its own name too
	}
	c.add(Entry{Kind: WentWrong, Text: why})
}

// Left lists for the user what is left to check of the work of w.
func (c *Chat) Left(w Worker) {
	c.add(Entry{Kind: ToCheck, Text: w.Title, List: slices.Clone(w.Report.Left), Worker: w.ID})
}

// Glimpse is what a chat shows beside those of other projects.
type Glimpse struct {
	// Question is the one that waits for the user. Its N is 0 when there is none.
	Question Entry
	// Last is what the user or the chat said last. Its N is 0 when nobody said anything.
	Last Entry
	// Trouble is why the chat does not go on.
	Trouble Trouble
	// Lists says that it has a list to work through.
	Lists bool
}

// Glimpse returns that of c.
func (c *Chat) Glimpse() Glimpse {
	seen := Glimpse{Trouble: c.Trouble, Lists: len(c.List.Items) > 0}
	for _, entry := range c.Entries {
		switch {
		case entry.Kind == FromUser || entry.Kind == FromChat:
			seen.Last = entry
		case entry.N == c.Question:
			seen.Question = entry
		}
	}
	return seen
}

// event is how the agent knows what qbs tells it from what the user says.
const event = "qbs-event"

// Tell has qbs tell the agent something. It reads that as it reads the user, so there is never
// a word of a worker, a file or a web page in it: those reach it only as the answer of a tool.
func (c *Chat) Tell(what string) {
	c.Unheard = append(c.Unheard, "<"+event+">"+what+"</"+event+">")
}

// WorkerEnded tells the agent and the user that w did.
func (c *Chat) WorkerEnded(w Worker) {
	if w.CutOff() {
		c.Note("Interrupted: " + w.Title)
		c.Tell(fmt.Sprintf("Worker %s was interrupted. %s What it made until then is kept, and nobody is at it now. It goes on when the user presses Carry on, or when you tell_worker so.", w.ID, w.Trouble.Text))
		return
	}
	if w.State == Asking {
		// Its words stay out of this: the chat reads them as the answer of a tool.
		c.Note("Waits for an answer: " + w.Title)
		c.Tell(fmt.Sprintf("Worker %s asks something and waits for the answer. Read its question with look_at_worker. Answer with tell_worker only what the user said or the project's notes say, and tell the user that you did. Otherwise use ask.", w.ID))
		return
	}
	c.Note(map[State]string{Finished: "Finished: ", Stopped: "Stopped: ", Failed: "Did not finish: "}[w.State] + w.Title)
	c.Tell(fmt.Sprintf("Worker %s ended. It is: %s. Read what it did with look_at_worker.", w.ID, w.State))
}

// WorkerCarriesOn tells them that the user had w go on.
func (c *Chat) WorkerCarriesOn(w Worker) {
	c.Note("Carries on: " + w.Title)
	c.Tell("The user had worker " + w.ID + " carry on. qbs tells you when it ends.")
}

// WorkerSilent tells them that nothing was heard of w for some time.
func (c *Chat) WorkerSilent(w Worker, since time.Duration) {
	minutes := int(since.Minutes())
	c.Note(fmt.Sprintf("Silent for %d minutes: %s", minutes, w.Title))
	c.Tell(fmt.Sprintf("Worker %s has been silent for %d minutes. A command that it runs may hang, such as one that waits for a password. Find out with look_at_worker and run. When a command hangs, use end_command and tell_worker how to do without it. When the worker itself hangs, use stop_worker. When it is only slow, leave it.", w.ID, minutes))
}

// Hear takes what the agent was not told yet, or "".
func (c *Chat) Hear() string {
	text := strings.Join(c.Unheard, "\n\n")
	c.Unheard = nil
	if text != "" {
		c.Handed = append(c.Handed, text)
	}
	return text
}

// Took says that the agent began with the first message that it was handed.
func (c *Chat) Took() {
	c.Answering = true
	if len(c.Handed) > 0 {
		c.Handed = c.Handed[1:]
	}
}

// TellAgain has the agent told once more what it was handed and never took.
func (c *Chat) TellAgain() { c.Unheard, c.Handed = append(c.Handed, c.Unheard...), nil }

// Open gets c ready to go on. An agent that was cut off in an answer is told so.
func (c *Chat) Open() {
	c.Trouble = Trouble{}
	c.TellAgain()
	if c.Answering {
		c.Answering = false
		c.Tell("You were interrupted before you were done with your last answer, so some of it may be half done. See how things are, then carry on.")
	}
}

// stoppedNote is what a chat says when the user ends what it was at.
const stoppedNote = "You stopped the chat"

// unanswered reports whether the user said something that nothing followed but what qbs noted,
// such as that a worker ended.
func (c *Chat) unanswered() bool {
	for _, entry := range slices.Backward(c.Entries) {
		if entry.Kind != Noted || entry.Text == stoppedNote {
			return entry.Kind == FromUser
		}
	}
	return false
}

// Waits reports whether something is still to be answered.
func (c *Chat) Waits() bool { return c.Answering || len(c.Handed) > 0 || c.unanswered() }

// Lost says why c does not go on when its qbs ended while there was something to answer.
func (c *Chat) Lost() {
	if c.Waits() && c.Trouble == (Trouble{}) {
		c.Trouble = ErrClosing
	}
}

// Halt says that the user stopped the agent in an answer, or left it at what cut it off. Its list
// stops with it, or the end of a worker would have it go on.
func (c *Chat) Halt() {
	c.Trouble = Trouble{}
	c.List.Stopped = true
	c.TellAgain()
	c.Answering = false
	c.Note(stoppedNote)
	c.Tell("The user stopped you before you were done. Do not go on with that unless they say so.")
}

// ChatSandbox names the sandbox of the project's chat, which holds nothing of the project.
func (p Project) ChatSandbox() string { return p.sandboxes() + "chat" }

// Workers names what all workers of the project share, and nobody else.
func (p Project) Workers() string { return p.sandboxes() + "workers" }

// Tool is something that a chat can have qbs do.
type Tool struct {
	Name, About string
	// Input is the JSON schema of what it takes.
	Input map[string]any
}

// Toolbox is all that a chat can do besides talking and searching the web. The rules that
// matter are behind it, since the agent may be led to use a tool by what it reads.
type Toolbox interface {
	// Tools returns those of the chat of project.
	Tools(project Project) []Tool
	// Use runs the tool called name for the chat of project, with input as JSON. An error is
	// told to the agent as one.
	Use(ctx context.Context, project Project, name string, input []byte) (string, error)
}

// Conversation is what an agent needs to be a chat.
type Conversation struct {
	Talk
	// Brief says how it works, and Tools and Use are all it can do.
	Brief string
	Tools []Tool
	Use   func(ctx context.Context, name string, input []byte) (string, error)
}

// Talker is an AI that can be a chat.
type Talker interface {
	// Name is what people call it.
	Name() string
	// SignedIn asks its command in sandbox, which runs.
	SignedIn(ctx context.Context, sandbox string) (bool, error)
	// Converse has it be a chat in sandbox until Listen says that there is no more. It has
	// the tools of the conversation and web search, and ends with a Trouble if it had others.
	Converse(ctx context.Context, sandbox string, conversation Conversation) error
}

// Booths are the sandboxes of chats. Each has the conversations of its own project, which no
// worker and no other chat gets.
type Booths interface {
	// Open starts the one of project, and makes it if there is none. It fails with a Trouble
	// that says so when sandboxes are not ready.
	Open(ctx context.Context, project Project) error
	// Close stops it and keeps it.
	Close(ctx context.Context, project Project) error
}

// Calls knows which chats this qbs has open.
type Calls interface {
	// Wake has the chat of project take what it has not heard, and opens it if it is not.
	Wake(project Project)
	// Show says how it is, for the page.
	Show(project Project, now Now)
	// Now returns that.
	Now(project Project) Now
	// End closes the one of project, or all there are when project is empty, and waits until
	// nothing of them runs any more. The conversations are kept.
	End(project Project)
	// Busy counts the chats that are at work.
	Busy() int
}

// Now is how a chat is at the moment.
type Now struct {
	// Open says that its agent is there or is being started, and Busy that it is at work.
	Open, Busy bool
	// Typing is what it is about to have said.
	Typing string
}
