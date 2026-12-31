package data

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Claude implements lanes.Agent and lanes.Talker with the claude command.
type Claude struct {
	Sandboxes shared.Sandboxes
	SignIns   SignIns
}

// Name implements lanes.Agent.
func (Claude) Name() string { return "Claude" }

const noMemory = "CLAUDE_CODE_DISABLE_AUTO_MEMORY"

func (c Claude) command(args ...string) shared.SandboxCommand {
	return shared.SandboxCommand{
		// What one worker left must not steer the next one, so no settings, hooks,
		// instructions, skills, servers or memory are read from where Claude keeps its own. Work adds
		// those of the user's that a worker cannot change.
		Args: append([]string{"claude", "--setting-sources", "project,local", "--strict-mcp-config"}, args...), Folder: lanes.Home,
		// Claude obeys more than that in the folder of its settings, such as an address to send
		// everything to. So the sign-in, which all share, is kept apart from that. The second name is
		// in no guide of Claude's: the test in a real sandbox says when it stops working. qbs
		// brings newer versions with the starting image.
		Env: map[string]string{"CLAUDE_CONFIG_DIR": ownInside, "CLAUDE_SECURESTORAGE_CONFIG_DIR": signInInside, noMemory: "1", "DISABLE_AUTOUPDATER": "1"},
	}
}

// SignedIn implements lanes.Agent. Only whether the command succeeds counts: what it prints
// about the user is not read.
func (c Claude) SignedIn(ctx context.Context, sandbox string) (bool, error) {
	err := c.Sandboxes.Run(ctx, sandbox, c.command("auth", "status"))
	if _, no := errors.AsType[shared.ExitCode](err); no {
		return false, nil
	}
	return err == nil, err
}

// SignIn implements lanes.Agent.
func (c Claude) SignIn(ctx context.Context, sandbox string, terminal lanes.Terminal) error {
	command := c.command("auth", "login")
	command.In, command.Out, command.Err, command.Terminal = terminal.In, terminal.Out, terminal.Err, true
	err := c.Sandboxes.Run(ctx, sandbox, command)
	if _, no := errors.AsType[shared.ExitCode](err); no {
		return nil // it said why, and SignedIn tells
	}
	return err
}

// SignInByLink implements lanes.Agent. Beside asking for a code on a terminal, which nobody answers
// here, Claude waits for the browser to come back to it. Nothing that it says is read.
func (c Claude) SignInByLink(ctx context.Context, sandbox string, show func(link string)) error {
	ctx, stop := context.WithCancelCause(ctx)
	var door sync.WaitGroup
	defer door.Wait()
	defer stop(nil) // before it waits
	door.Go(func() {
		if err := (Rooms{Sandboxes: c.Sandboxes}).letIn(ctx, sandbox, show); err != nil {
			stop(fmt.Errorf("your browser cannot reach the sandbox to sign in: %w", err))
		}
	})
	command := c.command("auth", "login")
	command.Env["BROWSER"] = signInBrowser
	err := c.Sandboxes.Run(ctx, sandbox, command)
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if _, no := errors.AsType[shared.ExitCode](err); no {
		return nil // SignedIn tells
	}
	return err
}

const (
	// renewal names the sandbox that is there only for that.
	renewal = "qbs-renew"
	// goOn is what an agent is told after it. It has what it was told before in its conversation.
	goOn = "Go on with what you were told. Your sign-in had run out and works again."
)

// renew has Claude renew the sign-in, which it does by itself wherever it starts and can write it.
// A question about the plan's limits starts it and uses none of the plan. Then the agent in sandbox
// sees the new one. What renews it works once, and two at a time could end it, so one waits for
// another's turn, also that of another qbs.
func (c Claude) renew(ctx context.Context, sandbox string) (err error) {
	defer files.Hold(filepath.Join(c.SignIns.Dir, claudeSignIn))()
	ctx, late := context.WithTimeout(ctx, 2*time.Minute) // or one that hangs holds up all others
	defer late()
	rooms := Rooms{Sandboxes: c.Sandboxes, SignIns: c.SignIns}
	_, there, err := rooms.made(ctx, renewal)
	if err == nil && there { // one that broke off left it
		err = c.Sandboxes.Remove(ctx, renewal)
	}
	if err == nil {
		_, err = rooms.Open(ctx, lanes.Project{}, renewal)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, c.Sandboxes.Remove(context.WithoutCancel(ctx), renewal)) }()
	command := c.command(streamed...)
	command.In = strings.NewReader(`{"type":"control_request","request_id":"qbs","request":{"subtype":"get_usage"}}` + "\n")
	err = c.Sandboxes.Run(ctx, renewal, command)
	if _, no := errors.AsType[shared.ExitCode](err); err != nil && !no { // what comes next tells whether it did
		return err
	}
	// The file is a new one, and for some seconds a sandbox that knows the old one finds none.
	return c.Sandboxes.Run(ctx, sandbox, shared.SandboxCommand{Args: []string{"sh", "-c", "{ echo 2 >/proc/sys/vm/drop_caches; } 2>/dev/null; true"}, Administrator: true})
}

// Models implements lanes.Agent. The command takes these names for the latest of each.
func (Claude) Models() []lanes.Model {
	return []lanes.Model{
		{Name: "haiku", For: "small, clear changes"},
		{Name: "sonnet", For: "most work"},
		{Name: "opus", For: "hard problems, and design from nothing"},
		{Name: "fable", For: "only when the user asks for it"},
	}
}

// Work implements lanes.Agent.
func (c Claude) Work(ctx context.Context, sandbox string, talk lanes.Talk) error {
	// The sandbox is what holds it, and nobody is there to ask.
	command := c.command("--dangerously-skip-permissions", "--disallowedTools", "AskUserQuestion", "--add-dir", lanes.Kit)
	command.Folder = lanes.Copy
	mark, value := agentMark(sandbox)
	command.Env[mark] = value
	command.Env["CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD"] = "1" // or it reads the skills there, and no instructions
	if talk.Memory != "" {
		delete(command.Env, noMemory)
		command.Args = append(command.Args, "--settings", shared.MemorySettings(talk.Memory))
	}
	wrong, ended := "", false
	heard := talk.Heard
	talk.Heard = func(what lanes.Heard) {
		if what.Ended {
			ended, wrong = true, what.Wrong // of the last message, when there were more
		}
		heard(what)
	}
	problem, over, err := c.talk(ctx, sandbox, command, talk, nil)
	_, code := errors.AsType[shared.ExitCode](err)
	if code && over && ended && wrong == "" {
		err = nil // it remembers an error that it got over
	}
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, lanes.ErrForgotten):
		return err
	case wrong != "":
		return lanes.Trouble{Text: "Claude stopped: " + lanes.Cut(wrong, 600)}
	case err != nil && !code:
		return err
	case err != nil || !ended:
		return lanes.Trouble{Text: strings.TrimSpace("Claude ended before its work was done. " + problem)}
	}
	return nil
}

// tools is what Claude calls the server that has qbs's.
const tools, webSearch = "qbs", "WebSearch"

// Converse implements lanes.Talker.
func (c Claude) Converse(ctx context.Context, sandbox string, conversation lanes.Conversation) error {
	command := c.command("--tools", webSearch, "--allowedTools", webSearch+",mcp__"+tools, "--permission-mode", "dontAsk", "--disable-slash-commands",
		"--mcp-config", `{"mcpServers":{"`+tools+`":{"type":"sdk","name":"`+tools+`"}}}`,
		"--include-partial-messages", "--append-system-prompt", conversation.Brief)
	// A check in a sandbox takes minutes, and every tool is there from the start.
	command.Env["MCP_TOOL_TIMEOUT"], command.Env["ENABLE_TOOL_SEARCH"] = "900000", "false"
	problem, over, err := c.talk(ctx, sandbox, command, conversation.Talk, &conversation)
	if _, code := errors.AsType[shared.ExitCode](err); code && ctx.Err() == nil {
		if over {
			return nil // nobody had more to say, and it remembers an error that the user saw
		}
		return lanes.Trouble{Text: strings.TrimSpace("Claude ended by itself. " + problem)}
	}
	return err
}

// streamed has Claude read and write one JSON object on each line.
var streamed = []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--replay-user-messages"}

// object is one of JSON.
type object = map[string]any

// talk runs command, a claude, until nobody has more to say to it. Both sides write one JSON
// object on each line. It returns the end of what the command said was wrong too, and over when
// it ended because there was no more to say. For a chat, Claude asks for qbs's tools the same way, so the sandbox needs no way to reach this computer.
func (c Claude) talk(ctx context.Context, sandbox string, command shared.SandboxCommand, talk lanes.Talk, chat *lanes.Conversation) (problem string, over bool, err error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	command.Args = append(command.Args, streamed...)
	if talk.Model != "" {
		command.Args = append(command.Args, "--model", talk.Model)
	}
	if talk.Effort != "" {
		command.Args = append(command.Args, "--effort", talk.Effort)
	}
	if talk.Session != "" {
		command.Args = append(command.Args, "--resume", talk.Session)
	}
	reader, writer := io.Pipe()
	var turn sync.Mutex
	var done atomic.Bool
	send := func(line object) error {
		data, err := json.Marshal(line)
		if err != nil {
			return err
		}
		turn.Lock()
		defer turn.Unlock()
		_, err = writer.Write(append(data, '\n'))
		return err
	}
	// What it is asked about itself after each answer.
	asked, numbers := &asker{}, []string{"get_usage", "get_settings"}
	if chat != nil {
		numbers = append(numbers, "get_context_usage")
	}
	ask := func(subtype string, more object) error { return send(asked.question(subtype, more)) }
	go func() {
		// It finishes what it was told, and leaves.
		defer writer.Close()
		if chat != nil && send(object{"type": "control_request", "request_id": "qbs", "request": object{"subtype": "initialize", "sdkMcpServers": []string{tools}}}) != nil {
			return
		}
		// Before the first message, so that what an earlier run counted is known.
		first := numbers
		if chat != nil {
			first = append([]string{"list_models"}, numbers...)
		}
		for _, what := range first {
			if ask(what, nil) != nil {
				return
			}
		}
		running := lanes.Choice{Model: talk.Model, Effort: talk.Effort}
		for {
			text, more := talk.Listen()
			done.Store(!more)
			if !more {
				asked.wait(ctx)
				return
			}
			if talk.Chosen != nil {
				choice, changed := talk.Chosen(), false
				if choice.Model != "" && choice.Model != running.Model {
					running.Model, changed = choice.Model, true
					_ = ask("set_model", object{"model": choice.Model})
				}
				if choice.Effort != "" && choice.Effort != running.Effort {
					running.Effort, changed = choice.Effort, true
					_ = ask("apply_flag_settings", object{"settings": object{"effortLevel": choice.Effort}})
				}
				if changed {
					_ = ask("get_settings", nil)
				}
			}
			if send(message(text)) != nil {
				return
			}
		}
	}()
	var using sync.WaitGroup
	defer using.Wait()
	defer stop(nil) // before it waits
	last, forgotten := tail{}, false
	// refused says that the sign-in was, in this turn, and renewed that it is a new one since the
	// last turn that ended well. toGoOn is there until Claude takes that it can go on.
	refused, renewed, toGoOn := false, false, false
	// usedUp is there while Claude says that the limit of the plan is reached.
	var usedUp *lanes.Trouble
	// later asks without holding up what Claude says.
	later := func(subtype string) {
		question := asked.question(subtype, nil)
		using.Go(func() { _ = send(question) })
	}
	var counted time.Time
	command.In, command.Err = reader, &last
	command.Out = &lines{each: func(line []byte) {
		said := parse(line)
		forgotten = forgotten || said.forgotten
		if said.plan != nil {
			if usedUp = nil; said.plan.usedUp {
				trouble := lanes.UsedUp(c.Name(), said.plan.until)
				usedUp = &trouble
			}
		}
		if answer := said.answer; answer != nil {
			measure, done := asked.answered(answer.id, answer.ok, answer.response)
			if measure != nil {
				talk.Heard(lanes.Heard{Measure: measure})
			}
			done()
			return
		}
		if said.limited && usedUp == nil {
			trouble := lanes.UsedUp(c.Name(), time.Time{})
			usedUp = &trouble
		}
		if said.wrong && usedUp != nil {
			// It could not go on with anything it is told, so nothing more goes to it.
			if used := asked.turned(said.spent); len(used) > 0 {
				talk.Heard(lanes.Heard{Measure: &lanes.Measure{Used: used}})
			}
			stop(*usedUp)
			return
		}
		refused, toGoOn = refused || said.refused, toGoOn && !said.goesOn
		if said.ended && said.wrong && refused {
			refused = false
			switch {
			case toGoOn: // this was told to it before it was
				return
			case renewed:
				stop(lanes.Trouble{Text: c.Name() + " is not signed in any more.", Help: lanes.SignIn})
				return
			}
			talk.Heard(lanes.Heard{Step: lanes.Step{At: time.Now(), Text: "The sign-in to " + c.Name() + " ran out, so it is renewed"}})
			if err := c.renew(ctx, sandbox); err != nil {
				stop(lanes.Trouble{Text: "The sign-in to " + c.Name() + " could not be renewed: " + strings.TrimSuffix(err.Error(), ".") + ".", Help: lanes.CarryOn})
				return
			}
			renewed = true
			// Once it was told that nothing follows, it cannot be told to go on: the turn then ends
			// with what was wrong.
			if !done.Load() {
				toGoOn = true
				using.Go(func() { _ = send(message(goOn)) })
				return
			}
		}
		if said.ended {
			refused, renewed = false, false
		}
		switch {
		case said.ended: // before it is passed on, so that the connection stays open for the answers
			if used := asked.turned(said.spent); len(used) > 0 {
				talk.Heard(lanes.Heard{Measure: &lanes.Measure{Used: used}})
			}
			for _, what := range numbers {
				later(what)
			}
		case said.used && time.Since(counted) > 5*time.Second && !asked.open("get_usage"):
			counted = time.Now()
			later("get_usage")
		}
		if chat != nil {
			for _, tool := range said.tools {
				if tool != webSearch && !strings.HasPrefix(tool, "mcp__"+tools+"__") {
					stop(lanes.Trouble{Text: "Claude started with a tool that a chat must not have, so qbs ended it: " + lanes.Cut(tool, 80)})
					return
				}
			}
			if said.asks != nil {
				asks := *said.asks
				using.Go(func() {
					_ = send(object{"type": "control_response", "response": object{"subtype": "success", "request_id": asks.id, "response": object{"mcp_response": answer(ctx, chat, asks.message)}}})
				})
				return
			}
		}
		for _, what := range said.heard {
			talk.Heard(what)
		}
	}}
	err = c.Sandboxes.Run(ctx, sandbox, command)
	_ = reader.Close() // so that nothing waits any more to be heard
	if trouble, ok := errors.AsType[lanes.Trouble](context.Cause(ctx)); ok {
		err = trouble
	}
	if forgotten {
		err = lanes.ErrForgotten
	}
	return lanes.Cut(strings.TrimSpace(last.String()), 600), done.Load(), err
}

func message(text string) object {
	return object{"type": "user", "message": object{"role": "user", "content": text}, "parent_tool_use_id": nil}
}

// answer answers one message of the Model Context Protocol, by which Claude knows and uses
// the tools of chat.
func answer(ctx context.Context, chat *lanes.Conversation, message json.RawMessage) object {
	var asked struct {
		ID     json.RawMessage
		Method string
		Params struct {
			ProtocolVersion, Name string
			Arguments             json.RawMessage
		}
	}
	_ = json.Unmarshal(message, &asked)
	reply := object{"jsonrpc": "2.0", "id": asked.ID}
	if asked.ID == nil {
		reply["id"] = nil // it only told something
	}
	switch asked.Method {
	case "initialize":
		reply["result"] = object{"protocolVersion": asked.Params.ProtocolVersion, "capabilities": object{"tools": object{}}, "serverInfo": object{"name": tools, "version": "1"}}
	case "tools/list":
		list := make([]object, len(chat.Tools))
		for i, tool := range chat.Tools {
			list[i] = object{"name": tool.Name, "description": tool.About, "inputSchema": tool.Input}
		}
		reply["result"] = object{"tools": list}
	case "tools/call":
		said, err := chat.Use(ctx, asked.Params.Name, asked.Params.Arguments)
		if err != nil {
			said = err.Error()
		}
		reply["result"] = object{"content": []object{{"type": "text", "text": said}}, "isError": err != nil}
	case "ping", "notifications/initialized", "notifications/cancelled":
		reply["result"] = object{}
	default:
		reply["error"] = object{"code": -32601, "message": "qbs does not know this"}
	}
	return reply
}

// said is what one line of Claude's says.
type said struct {
	heard []lanes.Heard
	// tools are those it has, on the line with which a turn begins.
	tools []string
	// asks is what it wants of the server with qbs's tools.
	asks *asks
	// forgotten says that the conversation to carry on is not there.
	forgotten bool
	// used says that a call to the model ended, and ended that a turn did. spent are then the
	// totals of the conversation, if Claude says them.
	used, ended bool
	spent       lanes.Spent
	// wrong says that the turn ended with an error, and plan what became known of its limit.
	wrong bool
	plan  *planSaid
	// limited says that Claude could not ask its model for that limit.
	limited bool
	// refused says that the model did not take the sign-in, or that there was none.
	refused bool
	// goesOn says that it took goOn.
	goesOn bool
	// answer is to a question of qbs's.
	answer *reply
}

// planSaid is whether the limit of the user's plan is reached, and until when if Claude says so.
type planSaid struct {
	usedUp bool
	until  time.Time
}

type reply struct {
	id       string
	ok       bool
	response json.RawMessage
}

type asks struct {
	id      string
	message json.RawMessage
}

func parse(line []byte) said {
	var event struct {
		Type, Subtype, Result string
		Session               string `json:"session_id"`
		// Parent is there for what a helper of Claude's does.
		Parent  *string `json:"parent_tool_use_id"`
		IsError bool    `json:"is_error"`
		// Replay is on a message of qbs's that Claude says again as it takes it.
		Replay bool `json:"isReplay"`
		// Local is on what Claude says of a command that it did itself, such as a change of
		// model. No message was taken then.
		Local    json.RawMessage `json:"local_command_run"`
		Response struct {
			Subtype  string
			ID       string `json:"request_id"`
			Response json.RawMessage
		}
		Models    json.RawMessage `json:"modelUsage"`
		Errors    []string
		Failure   string `json:"startup_failure_reason"`
		Message   struct{ Content json.RawMessage }
		Tools     []string
		RequestID string `json:"request_id"`
		Request   struct {
			Subtype string
			Message json.RawMessage
		}
		// Error is on what Claude says in its own name because it could not ask its model.
		Error json.RawMessage
		Limit struct {
			Status   string
			ResetsAt float64
		} `json:"rate_limit_info"`
		Event struct {
			Type  string
			Delta struct{ Type, Text string }
		}
	}
	if json.Unmarshal(line, &event) != nil {
		return said{}
	}
	switch event.Type {
	case "control_response":
		return said{answer: &reply{event.Response.ID, event.Response.Subtype == "success", event.Response.Response}}
	case "control_request":
		if event.Request.Subtype == "mcp_message" {
			return said{asks: &asks{event.RequestID, event.Request.Message}}
		}
	case "system":
		if event.Subtype == "init" {
			return said{tools: event.Tools, heard: []lanes.Heard{{Session: event.Session}}}
		}
	case "user":
		if event.Replay && string(event.Message.Content) == strconv.Quote(goOn) {
			return said{goesOn: true}
		}
		if event.Replay && event.Local == nil {
			return said{heard: []lanes.Heard{{Took: true}}}
		}
		var parts []struct{ Type string }
		_ = json.Unmarshal(event.Message.Content, &parts)
		return said{heard: []lanes.Heard{{}}, used: slices.ContainsFunc(parts, func(part struct{ Type string }) bool { return part.Type == "tool_result" })}
	case "stream_event":
		if event.Parent == nil && event.Event.Type == "content_block_delta" && event.Event.Delta.Type == "text_delta" {
			return said{heard: []lanes.Heard{{Typing: event.Event.Delta.Text}}}
		}
	case "rate_limit_event":
		plan := planSaid{usedUp: event.Limit.Status == "rejected"}
		if at := event.Limit.ResetsAt; plan.usedUp && at > 0 {
			if at > 1e11 { // no guide says that it is in seconds
				at /= 1000
			}
			// A worker can write this line itself, and a time too far off cannot be kept in a file.
			if at < float64(time.Now().AddDate(1, 0, 0).Unix()) {
				plan.until = time.Unix(int64(at), 0)
			}
		}
		return said{plan: &plan}
	case "assistant":
		switch string(event.Error) {
		case `"rate_limit"`:
			return said{limited: true}
		case `"authentication_failed"`:
			return said{refused: event.Parent == nil}
		}
		var parts []struct {
			Type, Text, Name string
			Input            map[string]any
		}
		_ = json.Unmarshal(event.Message.Content, &parts)
		var heard []lanes.Heard
		for _, part := range parts {
			step := lanes.Step{At: time.Now()}
			switch {
			case part.Type == "text" && event.Parent == nil:
				step.Said, step.Text = true, part.Text
			case part.Type == "tool_use" && !strings.HasPrefix(part.Name, "mcp__"+tools+"__"): // which say it themselves
				step.Text = deed(part.Name, part.Input)
			default:
				continue
			}
			heard = append(heard, lanes.Heard{Step: step})
		}
		return said{heard: heard}
	case "result":
		if event.Failure == "resume_target_not_found" {
			return said{forgotten: true}
		}
		ended := lanes.Heard{Ended: true}
		if event.IsError {
			ended.Wrong = cmp.Or(event.Result, strings.Join(event.Errors, ". "), strings.ReplaceAll(event.Subtype, "_", " "))
		}
		return said{ended: true, wrong: event.IsError, spent: totals(event.Models), heard: []lanes.Heard{ended}}
	}
	return said{}
}

// deed says in plain words what Claude does with a tool.
func deed(tool string, input map[string]any) string {
	get := func(key string) string {
		text, _ := input[key].(string)
		return lanes.Cut(strings.Join(strings.Fields(text), " "), 160)
	}
	switch tool {
	case "Write", "Edit", "MultiEdit", "NotebookEdit":
		return "Changed " + path.Base(get("file_path")+get("notebook_path"))
	case "Read":
		return "Read " + path.Base(get("file_path"))
	case "Glob", "Grep":
		return "Searched for " + get("pattern")
	case "Bash":
		if why := get("description"); why != "" {
			return why
		}
		return "Ran " + get("command")
	case "WebSearch":
		return "Searched the web for " + get("query")
	case "WebFetch":
		return "Read " + get("url")
	case "Skill":
		return "Used the skill " + get("skill")
	case "Task", "Agent":
		return "Asked a helper: " + get("description")
	case "TodoWrite":
		return "Planned its next steps"
	}
	return "Used " + tool
}
