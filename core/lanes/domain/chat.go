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
	// Unheard is what the agent was not told yet.
	Unheard []string
	// Trouble is why the chat does not go on.
	Trouble Trouble
	// Chosen is the model and effort that the user chose, and Running what it really ran on
	// when the agent was asked last.
	Chosen  Choice
	Running Running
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
}

// Glimpse returns that of c.
func (c *Chat) Glimpse() Glimpse {
	seen := Glimpse{Trouble: c.Trouble}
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
	c.Note(map[State]string{Finished: "Finished: ", Stopped: "Stopped: ", Failed: "Did not finish: "}[w.State] + w.Title)
	c.Tell(fmt.Sprintf("Worker %s ended. It is: %s. Read what it did with look_at_worker.", w.ID, w.State))
}

// Hear takes what the agent was not told yet, or "".
func (c *Chat) Hear() string {
	text := strings.Join(c.Unheard, "\n\n")
	c.Unheard = nil
	return text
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
	Tools() []Tool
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
}

// Now is how a chat is at the moment.
type Now struct {
	// Open says that its agent is there or is being started, and Busy that it is at work.
	Open, Busy bool
	// Typing is what it is about to have said.
	Typing string
}
