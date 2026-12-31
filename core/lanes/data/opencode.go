package data

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// OpenCode implements lanes.Agent with the opencode command, for the free models that its maker
// offers without an account: https://opencode.ai/docs/console/models/#free-models. They may only be
// asked by OpenCode itself, so nothing here does.
type OpenCode struct{ Sandboxes shared.Sandboxes }

// Name implements lanes.Agent.
func (OpenCode) Name() string { return "OpenCode" }

//go:embed opencode.sh
var openCodeScript string

// SignedIn implements lanes.Agent. Nobody has to be.
func (OpenCode) SignedIn(context.Context, string) (bool, error) { return true, nil }

// Models implements lanes.Agent. Of the free ones these two are run by somebody who, as OpenCode says,
// keeps nothing of what they are sent and does not learn from it. The others may.
func (OpenCode) Models() []lanes.Model {
	return []lanes.Model{
		{Name: "hy4-flash-free", For: "small, clear changes", Free: true},
		{Name: "deepseek-v4.1-flash-free", For: "small, clear changes that the other one failed at", Free: true},
	}
}

// Work implements lanes.Agent. OpenCode ends with each turn, so it hears a message once it has done what
// it was told before. It keeps its conversations in a database, which breaks when two machines share it,
// so what is kept for the next time is a copy of the conversation in a file.
func (o OpenCode) Work(ctx context.Context, sandbox string, talk lanes.Talk) error {
	_, own := inside(o.Name())
	rooms := Rooms{Sandboxes: o.Sandboxes}
	var said bytes.Buffer
	if err := rooms.script(ctx, sandbox, openCodeScript, nil, &said, own, lanes.Kit, talk.Model, talk.Session, lanes.Copy); err != nil {
		return err
	}
	if strings.TrimSpace(said.String()) == "forgotten" {
		return lanes.ErrForgotten
	}
	wrong := ""
	for {
		text, more := talk.Listen()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !more {
			break
		}
		turn := openCodeTurn{model: talk.Model, session: talk.Session, heard: talk.Heard}
		if err := o.turn(ctx, sandbox, text, &turn); err != nil {
			return err
		}
		talk.Session, wrong = turn.session, turn.wrong
		if talk.Session != "" {
			// It is needed only to carry on, so work that is done does not fail for it.
			_ = rooms.script(ctx, sandbox, `opencode export "$2" >"$1/$2.new" 2>/dev/null && mv "$1/$2.new" "$1/$2.json"`, nil, nil, own, talk.Session)
		}
		talk.Heard(lanes.Heard{Ended: true, Wrong: wrong})
	}
	if wrong != "" {
		return lanes.Trouble{Text: "OpenCode stopped: " + lanes.Cut(wrong, 600)}
	}
	return nil
}

// turn tells it text, and returns when it did what that says.
func (o OpenCode) turn(ctx context.Context, sandbox, text string, turn *openCodeTurn) error {
	mark, value := agentMark(sandbox)
	args := []string{"opencode", "run", "--format", "json", "--auto", "--title", "qbs", "--model", "opencode/" + turn.model, "--dir", lanes.Copy} // it does not look where it was started
	if turn.session != "" {
		args = append(args, "--session", turn.session)
	}
	var last tail
	err := o.Sandboxes.Run(ctx, sandbox, shared.SandboxCommand{
		Args: args, Folder: lanes.Copy, Env: map[string]string{mark: value, "OPENCODE_DISABLE_AUTOUPDATE": "1"},
		In: strings.NewReader(text), Out: &lines{each: turn.hear}, Err: &last,
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if _, code := errors.AsType[shared.ExitCode](err); !code && err != nil {
		return err
	}
	if err != nil && turn.wrong == "" {
		turn.wrong = cmp.Or(strings.TrimSpace(colours.ReplaceAllString(last.String(), "")), "it did not say why")
	}
	return nil
}

// colours are what a terminal shows as such.
var colours = regexp.MustCompile("\x1b\\[[0-9;]*m")

// session is what the name of a conversation looks like. It becomes part of a file's name.
var openCodeSession = regexp.MustCompile(`^ses_[A-Za-z0-9]{1,100}$`)

// openCodeTurn is what became of one message.
type openCodeTurn struct {
	model, session string
	heard          func(lanes.Heard)
	began          bool
	wrong          string
}

// openCodeTools are its names for what Claude calls otherwise.
var openCodeTools = map[string]string{
	"bash": "Bash", "read": "Read", "edit": "Edit", "write": "Write", "patch": "Edit", "glob": "Glob", "grep": "Grep",
	"webfetch": "WebFetch", "websearch": "WebSearch", "skill": "Skill", "task": "Task", "todowrite": "TodoWrite",
}

// hear takes one line of what it says.
func (t *openCodeTurn) hear(line []byte) {
	var event struct {
		Type, SessionID string
		Part            struct {
			Text, Tool string
			State      struct{ Input map[string]any }
			Tokens     struct {
				Input, Output, Reasoning int
				Cache                    struct{ Read, Write int }
			}
		}
		Error struct {
			Name string
			Data struct{ Message string }
		}
	}
	if json.Unmarshal(line, &event) != nil && event.Type == "" {
		return
	}
	if !t.began && openCodeSession.MatchString(event.SessionID) {
		t.began, t.session = true, event.SessionID
		t.heard(lanes.Heard{Session: t.session, Took: true})
	}
	step := lanes.Step{At: time.Now()}
	switch part := event.Part; event.Type {
	case "text":
		step.Said, step.Text = true, part.Text
	case "tool_use":
		input := part.State.Input
		if at, ok := input["filePath"]; ok {
			input["file_path"] = at
		}
		if name, ok := input["name"]; ok {
			input["skill"] = name
		}
		step.Text = deed(cmp.Or(openCodeTools[part.Tool], lanes.Cut(part.Tool, 80)), input)
	case "step_finish":
		used := lanes.Tokens{In: max(part.Tokens.Input, 0), Out: max(part.Tokens.Output, 0) + max(part.Tokens.Reasoning, 0), CacheRead: max(part.Tokens.Cache.Read, 0), CacheWritten: max(part.Tokens.Cache.Write, 0)}
		t.heard(lanes.Heard{Measure: &lanes.Measure{Used: lanes.Spent{t.model: used}}})
		return
	case "error":
		t.wrong = cmp.Or(event.Error.Data.Message, event.Error.Name, "it did not say why")
	}
	t.heard(lanes.Heard{Step: step})
}
