package data

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Claude implements lanes.Agent with the claude command.
type Claude struct {
	Sandboxes shared.Sandboxes
	SignIns   SignIns
}

// Name implements lanes.Agent.
func (Claude) Name() string { return "Claude" }

func (c Claude) command(args ...string) shared.SandboxCommand {
	return shared.SandboxCommand{
		// Every worker can write into the folder of the sign-in, so no settings, hooks,
		// instructions, skills, servers or memory are read from there: one project's worker
		// would steer the next one's.
		Args: append([]string{"claude", "--setting-sources", "project,local", "--strict-mcp-config"}, args...), Folder: lanes.Home,
		// qbs brings newer versions with the starting image.
		Env: map[string]string{"CLAUDE_CONFIG_DIR": signInInside, "CLAUDE_CODE_DISABLE_AUTO_MEMORY": "1", "DISABLE_AUTOUPDATER": "1"},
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

// Work implements lanes.Agent.
func (c Claude) Work(ctx context.Context, sandbox, task string, heard func(lanes.Step)) error {
	command := c.command("-p", "--output-format", "stream-json", "--verbose",
		// The sandbox is what holds it, and nobody is there to ask.
		"--dangerously-skip-permissions", "--disallowedTools", "AskUserQuestion")
	command.Folder, command.In = lanes.Copy, strings.NewReader(task)
	var problem tail
	wrong, ended := "", false
	command.Out, command.Err = &lines{each: func(line []byte) {
		said := parse(line)
		for _, step := range said.steps {
			step.At = time.Now()
			heard(step)
		}
		ended, wrong = ended || said.ended, wrong+said.wrong
	}}, &problem
	err := c.Sandboxes.Run(ctx, sandbox, command)
	_, code := errors.AsType[shared.ExitCode](err)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case wrong != "":
		return lanes.Trouble{Text: "Claude stopped: " + lanes.Cut(wrong, 600)}
	case err != nil && !code:
		return err
	case err != nil || !ended:
		return lanes.Trouble{Text: strings.TrimSpace("Claude ended before its work was done. " + lanes.Cut(strings.TrimSpace(problem.String()), 600))}
	}
	return nil
}

// said is what one line of Claude's says.
type said struct {
	steps []lanes.Step
	// ended says that it is the last, and wrong why Claude did not get to the end.
	ended bool
	wrong string
}

func parse(line []byte) said {
	var event struct {
		Type, Subtype, Result string
		// Parent is there for what a helper of Claude's does.
		Parent  *string `json:"parent_tool_use_id"`
		IsError bool    `json:"is_error"`
		Message struct{ Content json.RawMessage }
	}
	if json.Unmarshal(line, &event) != nil {
		return said{}
	}
	switch event.Type {
	case "assistant":
		var parts []struct {
			Type, Text, Name string
			Input            map[string]any
		}
		_ = json.Unmarshal(event.Message.Content, &parts)
		var steps []lanes.Step
		for _, part := range parts {
			switch {
			case part.Type == "text" && event.Parent == nil:
				steps = append(steps, lanes.Step{Said: true, Text: part.Text})
			case part.Type == "tool_use":
				steps = append(steps, lanes.Step{Text: deed(part.Name, part.Input)})
			}
		}
		return said{steps: steps}
	case "result":
		if !event.IsError {
			return said{ended: true}
		}
		if event.Result == "" {
			event.Result = strings.ReplaceAll(event.Subtype, "_", " ")
		}
		return said{ended: true, wrong: event.Result}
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
