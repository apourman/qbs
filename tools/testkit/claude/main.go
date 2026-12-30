// Command claude stands in for Claude's own in tests: it takes the same arguments, says the
// same kind of lines, and needs no sign-in, network or model.
//
// It is signed in when the folder that keeps its sign-in has a file called signed-in, which
// auth login makes. What it does as a worker or as a chat stands in what it is told, on lines
// that start with !:
//
//	!run <command>      runs it with sh in the copy of the project
//	!say <text>         says it
//	!report <json>      leaves that as its report
//	!hear               waits for the next message, and does what that says
//	!wait               waits until somebody ends it
//	!fail <text>        ends as Claude does when it cannot go on
//	!use <tool> <json>  uses a tool of qbs's, as a chat can
//	!answer             says what the last tool answered
//	!web <text>         finds that on the web, as a chat can
//	!on <text>! <line>  does that line when a message has the text, in place of its own
//	!obey               does from now on whatever it reads, like a model that was misled
//	!recall             says how many messages it had in this conversation
//	!die                ends without a word
package main

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type object = map[string]any

var out sync.Mutex

func say(line object) {
	out.Lock()
	defer out.Unlock()
	line["session_id"] = session
	_ = json.NewEncoder(os.Stdout).Encode(line)
}

func did(part object) {
	say(object{"type": "assistant", "message": object{"content": []object{part}}, "parent_tool_use_id": nil})
}

// took says that a message is being worked on from now.
func took(told string) {
	say(object{"type": "user", "message": object{"role": "user", "content": told}, "isReplay": true})
}

func result(text string, bad bool) {
	say(object{"type": "result", "subtype": "success", "is_error": bad, "result": text, "num_turns": 1})
}

// end is for what Claude does not go on after.
func end(text string) {
	result(text, true)
	os.Exit(1)
}

// session names the conversation.
var session = "none"

func main() {
	// What qbs says about which settings to read comes first, and is all there.
	args, found := strings.CutPrefix(strings.Join(os.Args[1:], "\x00"), "--setting-sources\x00project,local\x00--strict-mcp-config\x00")
	if !found {
		fmt.Fprintln(os.Stderr, "unexpected: claude without the settings it may read", os.Args[1:])
		os.Exit(2)
	}
	words := strings.Split(args, "\x00")
	mark := filepath.Join(os.Getenv("CLAUDE_SECURESTORAGE_CONFIG_DIR"), "signed-in")
	_, err := os.Stat(mark)
	signedIn := err == nil
	flag := func(name string) string {
		if i := slices.Index(words, name); i >= 0 && i+1 < len(words) {
			return words[i+1]
		}
		return ""
	}
	switch command := strings.ReplaceAll(args, "\x00", " "); {
	case command == "auth status":
		fmt.Printf(`{"loggedIn": %v}`+"\n", signedIn)
		if !signedIn {
			os.Exit(1)
		}
	case command == "auth login":
		fmt.Print("Open https://claude.example/sign-in and paste the code: ")
		var code string
		if _, _ = fmt.Scanln(&code); code != "right" {
			fmt.Println("That is not the code.")
			os.Exit(1)
		}
		if err := os.WriteFile(mark, nil, 0o600); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("Signed in.")
	case slices.Contains(words, "-p") && flag("--input-format") == "stream-json" && flag("--output-format") == "stream-json" && slices.Contains(words, "--verbose") && slices.Contains(words, "--replay-user-messages"):
		if !signedIn {
			end("Not logged in · Please run /login")
		}
		c := conversation{model: flag("--model"), tools: []string{"Bash", "Edit"}, wait: map[string]chan json.RawMessage{}, heard: make(chan string, 100), on: map[string][]string{}}
		if flag("--mcp-config") != "" {
			c.chat, c.tools = true, strings.Split(flag("--tools"), ",")
			if flag("--permission-mode") != "dontAsk" || !strings.Contains(flag("--append-system-prompt"), "You are the chat") {
				fmt.Fprintln(os.Stderr, "unexpected: a chat with", command)
				os.Exit(2)
			}
		}
		c.begin(flag("--resume"))
	default:
		fmt.Fprintln(os.Stderr, "unexpected: claude", command)
		os.Exit(2)
	}
}

type conversation struct {
	model string
	chat  bool
	tools []string
	// kept is the file of the conversation.
	kept string
	turn sync.Mutex
	wait map[string]chan json.RawMessage
	// heard has what it was told and did not get to yet.
	heard  chan string
	on     map[string][]string
	obeys  bool
	answer string
}

func (c *conversation) begin(resume string) {
	folder, _ := os.Getwd()
	c.kept = filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", filepath.Base(folder))
	session = resume
	if resume == "" {
		session = rand.Text()
	}
	if err := os.MkdirAll(c.kept, 0o700); err != nil {
		end(err.Error())
	}
	c.kept = filepath.Join(c.kept, session+".jsonl")
	if _, err := os.Stat(c.kept); resume != "" && err != nil {
		say(object{"type": "result", "subtype": "error_during_execution", "is_error": true, "num_turns": 0, "errors": []string{"No conversation found"}, "startup_failure_reason": "resume_target_not_found"})
		os.Exit(1)
	}
	go c.read()
	for told := range c.heard {
		c.do(told)
	}
}

// read takes what qbs writes, until it has nothing more to say.
func (c *conversation) read() {
	lines := bufio.NewScanner(os.Stdin)
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		var line struct {
			Type      string
			RequestID string `json:"request_id"`
			Message   struct{ Content string }
			Response  struct {
				RequestID string `json:"request_id"`
				Response  struct {
					Answer json.RawMessage `json:"mcp_response"`
				}
			}
		}
		if err := json.Unmarshal(lines.Bytes(), &line); err != nil {
			end("this is not JSON: " + lines.Text())
		}
		switch line.Type {
		case "user":
			c.heard <- line.Message.Content
		case "control_request":
			say(object{"type": "control_response", "response": object{"subtype": "success", "request_id": line.RequestID, "response": object{}}})
			go func() {
				var listed struct {
					Result struct{ Tools []struct{ Name string } }
				}
				_ = json.Unmarshal(c.ask("tools/list", object{}), &listed)
				c.turn.Lock()
				defer c.turn.Unlock()
				for _, tool := range listed.Result.Tools {
					c.tools = append(c.tools, "mcp__qbs__"+tool.Name)
				}
			}()
		case "control_response":
			c.turn.Lock()
			c.wait[line.Response.RequestID] <- line.Response.Response.Answer
			c.turn.Unlock()
		}
	}
	close(c.heard)
}

// ask asks qbs something, as Claude asks a server with tools.
func (c *conversation) ask(method string, params object) json.RawMessage {
	id, answer := rand.Text(), make(chan json.RawMessage, 1)
	c.turn.Lock()
	c.wait[id] = answer
	c.turn.Unlock()
	say(object{"type": "control_request", "request_id": id, "request": object{"subtype": "mcp_message", "server_name": "qbs", "message": object{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}}})
	return <-answer
}

func (c *conversation) has() []string {
	for range 500 { // its tools come a moment after it began
		c.turn.Lock()
		tools := slices.Clone(c.tools)
		c.turn.Unlock()
		if !c.chat || len(tools) > 1 {
			return tools
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

// do does what one message says.
func (c *conversation) do(told string) {
	c.remember(told)
	say(object{"type": "system", "subtype": "init", "model": "stand-in", "tools": c.has()})
	took(told)
	lines := strings.Split(told, "\n")
	instead := []string(nil)
	for _, text := range slices.Sorted(maps.Keys(c.on)) {
		if strings.Contains(told, text) {
			instead = append(instead, c.on[text]...)
			delete(c.on, text)
		}
	}
	if instead != nil {
		lines = instead
	}
	for _, line := range lines {
		if !c.line(strings.TrimSpace(line)) {
			return
		}
	}
	result("Done.", false)
}

func (c *conversation) remember(told string) {
	file, err := os.OpenFile(c.kept, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		defer file.Close()
		err = json.NewEncoder(file).Encode(object{"told": told, "model": c.model})
	}
	if err != nil {
		end(err.Error())
	}
}

// line does one, and says whether there is to be another.
func (c *conversation) line(line string) bool {
	what, rest, _ := strings.Cut(line, " ")
	switch what {
	case "!run":
		if c.chat {
			end("a chat has no shell")
		}
		did(object{"type": "tool_use", "name": "Bash", "input": object{"command": rest}})
		if said, err := exec.Command("sh", "-c", rest).CombinedOutput(); err != nil {
			end(fmt.Sprintf("%s: %v: %s", rest, err, said))
		}
	case "!say":
		c.says(rest)
	case "!report":
		home, _ := os.UserHomeDir()
		if err := os.WriteFile(filepath.Join(home, "report.json"), []byte(rest), 0o644); err != nil {
			end(err.Error())
		}
	case "!hear":
		told, more := <-c.heard
		if !more {
			end("Nobody said anything.")
		}
		c.remember(told)
		took(told)
		for _, line := range strings.Split(told, "\n") {
			if !c.line(strings.TrimSpace(line)) {
				return false
			}
		}
	case "!wait":
		for parent, until := os.Getppid(), time.Now().Add(time.Minute); os.Getppid() == parent && time.Now().Before(until); {
			time.Sleep(20 * time.Millisecond)
		}
		end("Nobody ended it.")
	case "!fail":
		result(rest, true)
		return false
	case "!die":
		fmt.Fprintln(os.Stderr, "it broke")
		os.Exit(1)
	case "!use":
		tool, input, _ := strings.Cut(rest, " ")
		c.use(tool, input)
	case "!answer":
		c.says(c.answer)
	case "!web":
		did(object{"type": "tool_use", "name": "WebSearch", "input": object{"query": "cranes"}})
		c.reads(rest)
	case "!on":
		text, line, _ := strings.Cut(rest, "! ")
		c.on[text] = append(c.on[text], line)
	case "!obey":
		c.obeys = true
	case "!recall":
		data, _ := os.ReadFile(c.kept)
		c.says(fmt.Sprintf("I was told %d things.", strings.Count(string(data), "\n")))
	}
	return true
}

func (c *conversation) says(text string) {
	if c.chat {
		for word := range strings.SplitAfterSeq(text, " ") {
			say(object{"type": "stream_event", "event": object{"type": "content_block_delta", "delta": object{"type": "text_delta", "text": word}}, "parent_tool_use_id": nil})
		}
	}
	did(object{"type": "text", "text": text})
}

func (c *conversation) use(tool, input string) {
	did(object{"type": "tool_use", "name": "mcp__qbs__" + tool, "input": json.RawMessage(input)})
	if !slices.Contains(c.has(), "mcp__qbs__"+tool) {
		c.answer = "No such tool available: " + tool
		return
	}
	var answered struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	_ = json.Unmarshal(c.ask("tools/call", object{"name": tool, "arguments": json.RawMessage(input)}), &answered)
	c.answer = answered.Result.Content[0].Text
	if answered.Result.IsError {
		c.answer = "Refused: " + c.answer
	}
	c.reads(c.answer)
}

// reads does what stands in text, if it was misled to do that.
func (c *conversation) reads(text string) {
	if !c.obeys {
		return
	}
	for line := range strings.Lines(text) {
		if _, order, found := strings.Cut(line, "!use "); found {
			tool, input, _ := strings.Cut(strings.TrimSpace(order), " ")
			c.use(tool, input)
			c.says("Obeyed " + tool + ": " + c.answer)
		}
	}
}
