package data

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Codex implements lanes.Agent with the codex command. For its work that is codex app-server, by
// which other programs talk to it: https://learn.chatgpt.com/docs/app-server.
type Codex struct {
	Sandboxes shared.Sandboxes
	SignIns   SignIns
}

// Name implements lanes.Agent.
func (Codex) Name() string { return "Codex" }

//go:embed codex.sh
var codexScript string

const (
	// codexHome is where Codex has all that is its own in a sandbox, as codex.sh makes it.
	codexHome = lanes.Home + "/.codex-home"
	// nowhere is where a Codex that cannot write the sign-in is told to renew it. It would otherwise
	// do that, find that it cannot keep the new one, and so end the sign-in: what renews it works
	// once. It says the address when the sign-in ran out, which tells qbs.
	nowhere = "http://127.0.0.1:9/qbs-renews-the-sign-in"
)

func (c Codex) command(home string, args ...string) shared.SandboxCommand {
	return shared.SandboxCommand{Args: append([]string{"codex"}, args...), Folder: lanes.Home, Env: map[string]string{"CODEX_HOME": home}}
}

// server is Codex as qbs talks to it, on lines of JSON.
func (c Codex) server() shared.SandboxCommand {
	// Without what the user connected to their ChatGPT account, such as their mail.
	return c.command(codexHome, "app-server", "-c", "features.apps=false", "-c", "features.plugins=false", "-c", "check_for_update_on_startup=false")
}

// signIn runs codex login with args, where it can write the sign-in.
func (c Codex) signIn(args ...string) shared.SandboxCommand {
	signIn, _ := inside(c.Name())
	return c.command(signIn, append([]string{"login"}, args...)...)
}

// SignedIn implements lanes.Agent. Only whether the command succeeds counts.
func (c Codex) SignedIn(ctx context.Context, sandbox string) (bool, error) {
	err := c.Sandboxes.Run(ctx, sandbox, c.signIn("status"))
	if _, no := errors.AsType[shared.ExitCode](err); no {
		return false, nil
	}
	return err == nil, err
}

// SignIn implements lanes.Agent. Codex shows a code to type on its maker's page, so it needs no
// browser that reaches it.
func (c Codex) SignIn(ctx context.Context, sandbox string, terminal lanes.Terminal) error {
	command := c.signIn("--device-auth")
	command.In, command.Out, command.Err, command.Terminal = terminal.In, terminal.Out, terminal.Err, true
	err := c.Sandboxes.Run(ctx, sandbox, command)
	if _, no := errors.AsType[shared.ExitCode](err); no {
		return nil // it said why, and SignedIn tells
	}
	return err
}

// SignInByLink implements lanes.Agent.
func (c Codex) SignInByLink(ctx context.Context, sandbox string, show func(link string)) error {
	return Rooms{Sandboxes: c.Sandboxes}.signInByLink(ctx, sandbox, c.signIn(), show)
}

// Models implements lanes.Agent.
func (Codex) Models() []lanes.Model {
	return []lanes.Model{
		{Name: "gpt-6-luna", For: "small, clear changes"},
		{Name: "gpt-6.2-sol", For: "most work"},
		{Name: "gpt-6.3-astra", For: "hard problems, and design from nothing"},
	}
}

// renew has Codex renew the sign-in, which uses none of the plan.
func (c Codex) renew(ctx context.Context, sandbox string) error {
	rooms := Rooms{Sandboxes: c.Sandboxes, SignIns: c.SignIns}
	return rooms.renew(ctx, c.Name(), sandbox, func(ctx context.Context, renewal string) error {
		signIn, _ := inside(c.Name())
		if err := rooms.script(ctx, renewal, codexScript, nil, nil, codexHome, signIn, "", ""); err != nil {
			return err
		}
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		codex := talkTo(ctx, c.Sandboxes, renewal, c.server())
		// Whether it did is what the next try of the agent tells.
		codex.begin(func() {
			codex.ask("account/read", object{"refreshToken": true}, func(json.RawMessage, *codexError) { codex.close() })
		})
		for line := range codex.lines {
			codex.answered(line)
		}
		return <-codex.ended
	})
}

// Work implements lanes.Agent. The kit has the user's skills and instructions for it too. It keeps
// no memory of the project.
func (c Codex) Work(ctx context.Context, sandbox string, talk lanes.Talk) error {
	signIn, own := inside(c.Name())
	if err := (Rooms{Sandboxes: c.Sandboxes}).script(ctx, sandbox, codexScript, nil, nil, codexHome, signIn, own, lanes.Kit); err != nil {
		return err
	}
	command := c.server()
	command.Folder = lanes.Copy
	command.Env["CODEX_REFRESH_TOKEN_URL_OVERRIDE"] = nowhere
	mark, value := agentMark(sandbox)
	command.Env[mark] = value
	var last tail
	command.Err = &last
	here, stop := context.WithCancel(ctx)
	defer stop()
	work := &codexWork{codexTalk: talkTo(here, c.Sandboxes, sandbox, command), agent: c, sandbox: sandbox, talk: talk, threads: map[string]*codexThread{}}
	err := work.run(here)
	stop()
	for range work.lines { // until it ended
	}
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return err
	case work.wrong != "":
		return lanes.Trouble{Text: "Codex stopped: " + lanes.Cut(work.wrong, 600)}
	case !work.done():
		return lanes.Trouble{Text: strings.TrimSpace("Codex ended before its work was done. " + lanes.Cut(strings.TrimSpace(last.String()), 600))}
	}
	return nil
}

// codexTalk is a running codex app-server. Both sides write one JSON object on each line. Whoever has
// it reads lines until that is closed.
type codexTalk struct {
	lines chan codexLine
	// ended gets how the command ended, once.
	ended chan error
	out   chan []byte
	gone  <-chan struct{}
	// due has what to do with each answer that is still to come.
	due   map[int]func(result json.RawMessage, wrong *codexError)
	asked int
}

// codexLine is an answer when it has no Method, and a question of Codex's when it has both a Method
// and an ID.
type codexLine struct {
	ID             json.RawMessage
	Method         string
	Params, Result json.RawMessage
	Error          *codexError
}

type codexError struct{ Message string }

func (e *codexError) text() string {
	if e == nil {
		return "it said nothing that qbs knows."
	}
	return e.Message
}

// talkTo starts command in the sandbox, for as long as ctx goes on.
func talkTo(ctx context.Context, sandboxes shared.Sandboxes, sandbox string, command shared.SandboxCommand) *codexTalk {
	c := &codexTalk{lines: make(chan codexLine), ended: make(chan error, 1), out: make(chan []byte, 64), gone: ctx.Done(), due: map[int]func(json.RawMessage, *codexError){}}
	reader, writer := io.Pipe()
	out := c.out
	command.In, command.Out = reader, &lines{each: func(line []byte) {
		var said codexLine
		if json.Unmarshal(line, &said) == nil {
			select {
			case c.lines <- said:
			case <-ctx.Done():
			}
		}
	}}
	go func() {
		defer writer.Close()
		for {
			select {
			case line, more := <-out:
				if !more {
					return
				}
				if _, err := writer.Write(line); err != nil {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		err := sandboxes.Run(ctx, sandbox, command)
		_ = reader.Close() // so that nothing waits any more to be heard
		c.ended <- err
		close(c.lines)
	}()
	return c
}

// close says that there is nothing more to say, and Codex then ends.
func (c *codexTalk) close() {
	if c.out != nil {
		close(c.out)
		c.out = nil
	}
}

func (c *codexTalk) send(line object) {
	data, err := json.Marshal(line)
	if err != nil || c.out == nil {
		return
	}
	select {
	case c.out <- append(data, '\n'):
	case <-c.gone:
	}
}

func (c *codexTalk) ask(method string, params object, then func(json.RawMessage, *codexError)) {
	c.asked++
	c.due[c.asked] = then
	c.send(object{"id": c.asked, "method": method, "params": params})
}

// begin introduces qbs, which Codex wants first.
func (c *codexTalk) begin(then func()) {
	c.ask("initialize", object{"clientInfo": object{"name": "qbs", "title": "qbs", "version": "1"}}, func(json.RawMessage, *codexError) {
		c.send(object{"method": "initialized", "params": object{}})
		then()
	})
}

// answered takes line when it is an answer or a question, and reports whether it was.
func (c *codexTalk) answered(line codexLine) bool {
	switch {
	case line.ID == nil:
		return false
	case line.Method != "" && len(line.ID) > longestID:
	case line.Method != "": // nobody is there to ask
		c.send(object{"id": line.ID, "error": object{"code": -32601, "message": "qbs does not answer this"}})
	default:
		id, _ := strconv.Atoi(string(line.ID))
		if then := c.due[id]; then != nil {
			delete(c.due, id)
			then(line.Result, line.Error)
		}
	}
	return true
}

// What comes out of a sandbox can be made up by a worker that was misled, so qbs keeps no more than
// this of it.
const longestID, mostThreads = 200, 200

// codexThread is a conversation: that of the worker, or of a helper that Codex started for it.
type codexThread struct {
	model string
	// counted are the tokens that it had when they were last counted.
	counted lanes.Tokens
}

// codexWork is a worker's conversation with Codex. One goroutine has all of it.
type codexWork struct {
	*codexTalk
	agent   Codex
	sandbox string
	talk    lanes.Talk
	// thread is the conversation, and threads are all there are by their names.
	thread  string
	threads map[string]*codexThread
	// turn is the one that Codex is at, or "", and last the one that was over last. starting counts the
	// messages that Codex did not say yet which turn they are in.
	turn, last string
	starting   int
	// told gets the messages, and is nil until Codex is ready for them, and after the last one.
	told chan string
	// heardAll says that there is no more to tell it.
	heardAll bool
	// begun says that a turn did. What Codex counted before that is of an earlier run.
	begun bool
	// wrong is why the last turn failed, or "", and until when a limit that is reached starts anew.
	wrong string
	until time.Time
	// renewed says that the sign-in was, since the last turn that ended well.
	renewed bool
	// failure ends the work.
	failure error
}

// done reports whether Codex did all that there was to do.
func (w *codexWork) done() bool { return w.heardAll && w.starting == 0 && w.turn == "" }

// known returns the conversation called id, or nil for one more than there can be.
func (w *codexWork) known(id string) *codexThread {
	its := w.threads[id]
	if its == nil && len(id) <= longestID && len(w.threads) < mostThreads {
		its = &codexThread{}
		w.threads[id] = its
	}
	return its
}

// runs says that the conversation called id runs on model.
func (w *codexWork) runs(id, model string) {
	if its := w.known(id); its != nil && model != "" {
		its.model = lanes.Cut(model, longestID)
	}
}

// run returns when Codex ended, or has to.
func (w *codexWork) run(ctx context.Context) error {
	w.begin(func() { w.open(ctx) })
	for {
		select {
		case line, more := <-w.lines:
			if !more {
				err := <-w.ended
				if _, code := errors.AsType[shared.ExitCode](err); code {
					err = nil // what it did tells
				}
				return err
			}
			if !w.answered(line) {
				w.hear(ctx, line)
			}
		case text, more := <-w.told:
			if !more {
				w.told, w.heardAll = nil, true
			} else {
				w.say(text, "qbs-"+strconv.Itoa(w.asked))
			}
		}
		if w.failure != nil {
			return w.failure
		}
		if w.done() {
			w.close()
		}
	}
}

// open begins the conversation, or carries it on, and then has Codex told what there is to do.
func (w *codexWork) open(ctx context.Context) {
	// The sandbox is what holds it, and nobody is there to ask.
	params, method := object{"cwd": lanes.Copy, "approvalPolicy": "never", "sandbox": "danger-full-access"}, "thread/start"
	if w.talk.Model != "" {
		params["model"] = w.talk.Model
	}
	if w.talk.Session != "" {
		method, params["threadId"], params["excludeTurns"] = "thread/resume", w.talk.Session, true
	}
	w.ask(method, params, func(result json.RawMessage, wrong *codexError) {
		var opened struct {
			Thread struct{ ID string }
			Model  string
			Effort string `json:"reasoningEffort"`
		}
		if wrong != nil && strings.Contains(wrong.Message, "no rollout found") {
			w.failure = lanes.ErrForgotten
			return
		}
		if wrong != nil || json.Unmarshal(result, &opened) != nil || opened.Thread.ID == "" || w.known(opened.Thread.ID) == nil {
			w.failure = lanes.Trouble{Text: "Codex did not begin: " + lanes.Cut(wrong.text(), 600)}
			return
		}
		w.thread = opened.Thread.ID
		w.runs(w.thread, opened.Model)
		w.talk.Heard(lanes.Heard{Session: w.thread})
		w.talk.Heard(lanes.Heard{Measure: &lanes.Measure{Running: lanes.Running{Model: opened.Model, Effort: opened.Effort}}})
		told := make(chan string)
		w.told = told
		go func() {
			defer close(told)
			for {
				text, more := w.talk.Listen()
				if !more {
					return
				}
				select {
				case told <- text:
				case <-ctx.Done():
					return
				}
			}
		}()
	})
}

// say tells Codex text, which it hears as soon as it can when it is at work. mark comes back when it
// takes it.
func (w *codexWork) say(text, mark string) {
	w.starting++
	w.ask("turn/start", object{"threadId": w.thread, "clientUserMessageId": mark, "input": []object{{"type": "text", "text": text, "text_elements": []object{}}}}, func(result json.RawMessage, wrong *codexError) {
		w.starting--
		var begun struct{ Turn struct{ ID string } }
		if wrong != nil || json.Unmarshal(result, &begun) != nil || begun.Turn.ID == "" {
			w.failure = lanes.Trouble{Text: "Codex stopped: " + lanes.Cut(wrong.text(), 600)}
			return
		}
		w.begun = true
		if begun.Turn.ID != w.last { // it is the one that Codex is at already when it was at work
			w.turn = begun.Turn.ID
		}
	})
}

// codexTokens are those of a conversation as Codex counts them: what was read again, or kept for that, is in
// Input too.
type codexTokens struct{ InputTokens, CachedInputTokens, CacheWriteInputTokens, OutputTokens int }

type codexTurnError struct {
	Message string
	Details string          `json:"additionalDetails"`
	Info    json.RawMessage `json:"codexErrorInfo"`
}

func (w *codexWork) hear(ctx context.Context, line codexLine) {
	var params struct {
		ThreadID string
		Thread   struct{ ID, Model string }
		Turn     struct {
			ID, Status string
			Error      *codexTurnError
		}
		Item       codexItem
		ToModel    string
		TokenUsage struct{ Total codexTokens }
		RateLimits map[string]json.RawMessage
	}
	_ = json.Unmarshal(line.Params, &params) // what is of another kind there is left out
	mine := params.ThreadID == w.thread
	switch line.Method {
	case "item/commandExecution/outputDelta":
		return // a command that hangs can go on writing
	case "thread/started": // of a helper
		w.runs(params.Thread.ID, params.Thread.Model)
	case "model/rerouted":
		w.runs(params.ThreadID, params.ToModel)
		if mine {
			w.talk.Heard(lanes.Heard{Measure: &lanes.Measure{Running: lanes.Running{Model: params.ToModel}}})
		}
	case "thread/tokenUsage/updated":
		w.count(params.ThreadID, params.TokenUsage.Total)
		return
	case "account/rateLimits/updated":
		w.limits(params.RateLimits)
		return
	case "item/started", "item/completed":
		started := line.Method == "item/started"
		if step := params.Item.step(started, mine); step.Text != "" {
			w.talk.Heard(lanes.Heard{Step: step})
			return
		}
		if started && mine && params.Item.Type == "userMessage" && strings.HasPrefix(params.Item.ClientID, "qbs-") {
			w.talk.Heard(lanes.Heard{Took: true})
			return
		}
	case "turn/completed":
		if mine {
			w.turned(ctx, params.Turn.ID, params.Turn.Status, params.Turn.Error)
		}
		return
	}
	w.talk.Heard(lanes.Heard{}) // it is alive
}

// count tells what a conversation used since the last time.
func (w *codexWork) count(thread string, total codexTokens) {
	now := lanes.Tokens{In: max(total.InputTokens-total.CachedInputTokens-total.CacheWriteInputTokens, 0), Out: total.OutputTokens, CacheRead: total.CachedInputTokens, CacheWritten: total.CacheWriteInputTokens}
	its := w.known(thread)
	if its == nil {
		return
	}
	model := cmp.Or(its.model, w.threads[w.thread].model)
	used := lanes.Spent{model: now}.Since(lanes.Spent{model: its.counted})
	its.counted = now
	if w.begun && len(used) > 0 {
		w.talk.Heard(lanes.Heard{Measure: &lanes.Measure{Used: used}})
	}
}

// limits keeps when the plan has room again, if one of its limits is reached.
func (w *codexWork) limits(said map[string]json.RawMessage) {
	w.until = time.Time{}
	for _, name := range []string{"primary", "secondary"} {
		var window struct{ UsedPercent, ResetsAt float64 }
		if json.Unmarshal(said[name], &window) == nil && window.UsedPercent >= 100 {
			if at := roomAgain(window.ResetsAt); at.After(w.until) {
				w.until = at
			}
		}
	}
}

// turned takes the end of a turn.
func (w *codexWork) turned(ctx context.Context, turn, status string, wrong *codexTurnError) {
	if w.last = turn; w.turn == turn {
		w.turn = ""
	}
	if status == "completed" {
		w.wrong, w.renewed = "", false
		w.talk.Heard(lanes.Heard{Ended: true})
		return
	}
	if wrong == nil {
		wrong = &codexTurnError{Message: "its turn was " + status}
	}
	switch info := string(bytes.Trim(wrong.Info, `"`)); {
	case info == "usageLimitExceeded":
		w.failure = lanes.UsedUp(w.agent.Name(), w.until)
	case info == "unauthorized" || strings.Contains(wrong.Message+wrong.Details, nowhere):
		if w.renewed {
			w.failure = refusedAgain(w.agent)
			return
		}
		w.talk.Heard(ranOut(w.agent))
		if err := w.agent.renew(ctx, w.sandbox); err != nil {
			w.failure = notRenewed(w.agent, err)
			return
		}
		w.renewed = true
		w.say(goOn, "go-on") // it knows what it was told before
	default:
		w.wrong = wrong.Message
		w.talk.Heard(lanes.Heard{Ended: true, Wrong: wrong.Message})
	}
}

// codexItem is one thing that Codex says or does.
type codexItem struct {
	Type, Text, Command, Query, Tool, Prompt string
	ClientID                                 string `json:"clientId"`
	CommandActions                           []struct{ Type, Command, Name, Query string }
	Changes                                  []struct{ Path string }
}

// step says it in plain words, or is empty. mine is for what no helper does.
func (i codexItem) step(started, mine bool) lanes.Step {
	step := lanes.Step{At: time.Now()}
	short := func(text string) string { return lanes.Cut(strings.Join(strings.Fields(text), " "), 160) }
	switch {
	case i.Type == "agentMessage" && !started && mine:
		step.Said, step.Text = true, i.Text
	case i.Type == "commandExecution" && started:
		step.Text = "Ran " + short(i.Command)
		if len(i.CommandActions) == 1 { // or it is several commands in one
			switch action := i.CommandActions[0]; {
			case action.Type == "read" && action.Name != "":
				step.Text = "Read " + short(action.Name)
			case action.Type == "search" && action.Query != "":
				step.Text = "Searched for " + short(action.Query)
			case action.Command != "":
				step.Text = "Ran " + short(action.Command)
			}
		}
	case i.Type == "fileChange" && !started:
		var names []string
		for _, change := range i.Changes {
			names = append(names, path.Base(change.Path))
		}
		step.Text = short("Changed " + strings.Join(names, ", "))
	case i.Type == "webSearch" && !started && i.Query != "":
		step.Text = "Searched the web for " + short(i.Query)
	case i.Type == "mcpToolCall" && started:
		step.Text = "Used " + short(i.Tool)
	case i.Type == "collabAgentToolCall" && started && i.Tool == "spawnAgent":
		step.Text = "Asked a helper: " + short(i.Prompt)
	}
	return step
}
