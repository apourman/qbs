// Command claude stands in for Claude's own in tests: it takes the same arguments, says the
// same kind of lines, and needs no sign-in, network or model.
//
// It is signed in when the folder that keeps its sign-in has a file called signed-in, which
// auth login makes: on a terminal for the code right, and with a BROWSER once that came back from
// the page it was told to open, with ?code=right. /login stands for its prompt for a Console
// account: the word console leaves a profile in the folder for those, and key leaves an API key
// with its settings. Either way of signing in ends the other. What it does as a worker or as a chat stands in what it is told, on lines
// that start with !:
//
//	!run <command>      runs it with sh in the copy of the project
//	!say <text>         says it
//	!report <json>      leaves that as its report
//	!hear               waits for the next message, and does what that says
//	!wait               waits until somebody ends it
//	!try <command>      as !run, and goes on when the command fails
//	!limit <seconds>    says that the plan's limit is reached, for so long, and ends the turn
//	!later <line>       does that line with the next message, also after somebody ended it
//	!fail <text>        ends as Claude does when it cannot go on
//	!use <tool> <json>  uses a tool of qbs's, as a chat can
//	!answer             says what the last tool answered
//	!web <text>         finds that on the web, as a chat can
//	!on <text>! <line>  does that line when a message has the text, in place of its own
//	!obey               does from now on whatever it reads, like a model that was misled
//	!recall             says how many messages it had in this conversation
//	!die                ends without a word
//
// It answers qbs's questions about itself as Claude does: the model and effort, how full the
// conversation is, the tokens of the conversation, which it keeps across runs, and made-up
// limits of a plan. A file called plan next to the sign-in changes what it says of those: none
// for a sign-in without limits, or else the JSON to say for rate_limits. While a file called
// ran-out is there, no message gets further than that the sign-in is refused. It goes when claude
// starts where it can write the sign-in, unless it says "for good".
package main

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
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

// result ends a turn, with the tokens of the conversation so far.
func result(text string, bad bool, used map[string]tokens) {
	say(object{"type": "result", "subtype": "success", "is_error": bad, "result": text, "num_turns": 1, "modelUsage": used})
}

// end is for what Claude does not go on after.
func end(text string) {
	result(text, true, nil)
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
	signedIn := there(mark) || there(profile) || there(apiKey)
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
	case command == "auth login" && os.Getenv("BROWSER") != "":
		signInByBrowser(mark)
	case command == "/login --tools ":
		fmt.Print("Anthropic Console account. How do you want to sign in? ")
		var way string
		_, _ = fmt.Scanln(&way)
		left := map[string]string{"console": profile, "key": apiKey}[way]
		if left == "" {
			os.Exit(1)
		}
		signOut(mark)
		if err := os.MkdirAll(filepath.Dir(left), 0o700); err != nil {
			end(err.Error())
		}
		if err := os.WriteFile(left, nil, 0o600); err != nil {
			end(err.Error())
		}
		fmt.Println("Signed in.")
	case command == "auth login":
		fmt.Print("Open https://claude.example/sign-in and paste the code: ")
		var code string
		if _, _ = fmt.Scanln(&code); code != "right" {
			fmt.Println("That is not the code.")
			os.Exit(1)
		}
		signOut(mark)
		if err := os.WriteFile(mark, nil, 0o600); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("Signed in.")
	case slices.Contains(words, "-p") && flag("--input-format") == "stream-json" && flag("--output-format") == "stream-json" && slices.Contains(words, "--verbose") && slices.Contains(words, "--replay-user-messages"):
		if !signedIn {
			end("Not logged in · Please run /login")
		}
		c := conversation{model: flag("--model"), effort: flag("--effort"), tools: []string{"Bash", "Edit"}, wait: map[string]chan json.RawMessage{}, heard: make(chan string, 100), on: map[string][]string{}}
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

// What signing in with a Console account leaves: a profile, or an API key with the settings.
var (
	profile = filepath.Join(os.Getenv("ANTHROPIC_CONFIG_DIR"), "configs", "default.json")
	apiKey  = filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "api-key")
)

func there(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

// signOut ends what an earlier sign-in left, as Claude does before a new one.
func signOut(mark string) {
	for _, file := range []string{mark, profile, apiKey} {
		_ = os.Remove(file)
	}
}

// signInByBrowser waits for the browser at a port of its own, as Claude does.
func signInByBrowser(mark string) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		back := url.QueryEscape(fmt.Sprintf("http://localhost:%d/callback", listener.Addr().(*net.TCPAddr).Port))
		err = exec.Command("sh", os.Getenv("BROWSER"), "https://claude.example/authorize?redirect_uri="+back+"&state=made-up").Run()
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	_ = http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" || r.FormValue("state") != "made-up" {
			return
		}
		code := 1
		signOut(mark)
		if r.FormValue("code") == "right" && os.WriteFile(mark, nil, 0o600) == nil {
			code = 0
		}
		w.Header().Set("access-control-allow-origin", "*") // a test's page asks for it
		fmt.Fprint(w, "You can close this window.")
		_ = http.NewResponseController(w).Flush()
		go func() { time.Sleep(200 * time.Millisecond); os.Exit(code) }()
	}))
}

// offered are the models that it says it can be set to.
var offered = []struct{ value, model string }{
	{"default", "claude-opus-5-5"}, {"opus", "claude-opus-5-5"}, {"sonnet", "claude-sonnet-5-5"}, {"haiku", "claude-haiku-5-5"},
}

func named(value string) string {
	for _, offer := range offered {
		if offer.value == value {
			return offer.model
		}
	}
	return value
}

type tokens struct {
	InputTokens              int `json:"inputTokens"`
	OutputTokens             int `json:"outputTokens"`
	CacheReadInputTokens     int `json:"cacheReadInputTokens"`
	CacheCreationInputTokens int `json:"cacheCreationInputTokens"`
	// Claude says money too, which qbs must not show.
	CostUSD float64 `json:"costUSD"`
}

// state is what Claude keeps of a conversation beside what was said.
type state struct {
	Model string
	Used  map[string]tokens
	Later []string
}

type conversation struct {
	model, effort string
	// state is read and written with turn.
	state state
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
	// refused are the lines of messages that it could not work on, which it knows with the next.
	refused []string
}

// ranOut says that the sign-in did.
var ranOut = filepath.Join(os.Getenv("CLAUDE_SECURESTORAGE_CONFIG_DIR"), "ran-out")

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
	readOnly := slices.ContainsFunc(filepath.SplitList(os.Getenv("STAND_IN_READ_ONLY")), func(at string) bool { return filepath.Clean(at) == filepath.Dir(ranOut) })
	if data, _ := os.ReadFile(ranOut); string(data) != "for good" && !readOnly {
		_ = os.Remove(ranOut)
	}
	if _, err := os.Stat(c.kept); resume != "" && err != nil {
		say(object{"type": "result", "subtype": "error_during_execution", "is_error": true, "num_turns": 0, "errors": []string{"No conversation found"}, "startup_failure_reason": "resume_target_not_found"})
		os.Exit(1)
	}
	if data, err := os.ReadFile(c.kept + ".state"); err == nil {
		_ = json.Unmarshal(data, &c.state)
	}
	// It goes on with the model it had, unless it is told another.
	if c.model != "" {
		c.state.Model = named(c.model)
	} else if c.state.Model == "" {
		c.state.Model = named("default")
	}
	if c.effort == "" {
		c.effort = "medium"
	}
	if c.state.Used == nil {
		c.state.Used = map[string]tokens{}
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
			Request   struct {
				Subtype, Model string
				Settings       struct {
					Effort string `json:"effortLevel"`
				}
			}
			Message  struct{ Content string }
			Response struct {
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
			answer := object{}
			c.turn.Lock()
			switch line.Request.Subtype {
			case "get_usage":
				answer = c.usage()
			case "get_settings":
				answer = object{"applied": object{"model": c.state.Model, "effort": c.effort}}
			case "get_context_usage":
				full := 0
				for _, t := range c.state.Used {
					full += t.OutputTokens * 8 // 4000 for each call
				}
				answer = object{"totalTokens": min(full, 200_000), "maxTokens": 200_000}
			case "list_models":
				var models []object
				for _, offer := range offered {
					model := object{"value": offer.value, "resolvedModel": offer.model, "displayName": offer.value, "description": "$1 per Mtok", "supportsEffort": offer.value != "haiku"}
					if offer.value != "haiku" {
						model["supportedEffortLevels"] = []string{"low", "medium", "high"}
					}
					models = append(models, model)
				}
				answer = object{"models": models}
			case "set_model":
				c.state.Model = named(line.Request.Model)
				c.save()
				answer = object{"model": c.state.Model}
				say(object{"type": "user", "message": object{"role": "user", "content": "<local-command-stdout>Set model</local-command-stdout>"}, "isReplay": true, "local_command_run": object{"command": "model"}})
			case "apply_flag_settings":
				c.effort = line.Request.Settings.Effort
			}
			c.turn.Unlock()
			say(object{"type": "control_response", "response": object{"subtype": "success", "request_id": line.RequestID, "response": answer}})
			if line.Request.Subtype != "initialize" {
				continue
			}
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

// usage is what get_usage answers. The caller holds turn, and may let go of it before it says that.
func (c *conversation) usage() object {
	var total float64
	for _, t := range c.state.Used {
		total += t.CostUSD
	}
	answer := object{"session": object{"total_cost_usd": total, "model_usage": maps.Clone(c.state.Used)}, "subscription_type": "max", "rate_limits_available": true}
	window := func(kind string, percent int, resets time.Duration) object {
		return object{"kind": kind, "percent": percent, "resets_at": time.Now().Add(resets).Format(time.RFC3339)}
	}
	answer["rate_limits"] = object{
		"limits":      []object{window("session", 18, 2*time.Hour), window("weekly_all", 54, 70*time.Hour)},
		"extra_usage": object{"is_enabled": true, "monthly_limit": 5000, "used_credits": 1234, "currency": "USD"},
	}
	switch data, err := os.ReadFile(filepath.Join(os.Getenv("CLAUDE_SECURESTORAGE_CONFIG_DIR"), "plan")); {
	case err != nil:
	case strings.TrimSpace(string(data)) == "none":
		answer["subscription_type"], answer["rate_limits_available"], answer["rate_limits"] = nil, false, nil
	default:
		answer["rate_limits"] = json.RawMessage(data)
	}
	return answer
}

// save keeps what outlives this run. The caller holds turn.
func (c *conversation) save() {
	data, err := json.Marshal(c.state)
	if err == nil {
		err = os.WriteFile(c.kept+".state", data, 0o600)
	}
	if err != nil {
		end(err.Error())
	}
}

// used counts one call to the model, always with the same numbers.
func (c *conversation) used() {
	c.turn.Lock()
	defer c.turn.Unlock()
	t := c.state.Used[c.state.Model]
	c.state.Used[c.state.Model] = tokens{t.InputTokens + 1200, t.OutputTokens + 500, t.CacheReadInputTokens + 8000, t.CacheCreationInputTokens + 300, t.CostUSD + 0.01}
	c.save()
}

// called says that a tool gave its result, which is when Claude has asked its model again.
func (c *conversation) called() {
	c.used()
	say(object{"type": "user", "message": object{"role": "user", "content": []object{{"type": "tool_result", "content": "ok"}}}, "parent_tool_use_id": nil})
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
	lines := append(c.refused, strings.Split(told, "\n")...)
	if there(ranOut) {
		c.refused = lines
		if there(profile) {
			// Claude cannot write the lock that renewing a profile takes, and says so.
			text := "API Error: EROFS: read-only file system, mkdir '" + filepath.Join(filepath.Dir(ranOut), "credentials.lock") + "'"
			say(object{"type": "assistant", "error": "unknown", "message": object{"model": "<synthetic>", "content": []object{{"type": "text", "text": text}}}, "parent_tool_use_id": nil})
			result(text, true, c.state.Used)
			return
		}
		say(object{"type": "assistant", "error": "authentication_failed", "message": object{"content": []object{{"type": "text", "text": "Failed to authenticate"}}}, "parent_tool_use_id": nil})
		result("Failed to authenticate", true, c.state.Used)
		return
	}
	c.refused = nil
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
	c.turn.Lock()
	lines = append(lines, c.state.Later...)
	c.state.Later = nil
	c.save()
	c.turn.Unlock()
	for _, line := range lines {
		if !c.line(strings.TrimSpace(line)) {
			return
		}
	}
	c.used()
	result("Done.", false, c.state.Used)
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
		c.called()
	case "!try":
		did(object{"type": "tool_use", "name": "Bash", "input": object{"command": rest}})
		if err := exec.Command("sh", "-c", rest).Run(); err != nil {
			c.says("That ended: " + err.Error())
		}
		c.called()
	case "!limit":
		seconds, _ := strconv.Atoi(rest)
		say(object{"type": "rate_limit_event", "rate_limit_info": object{"status": "rejected", "resetsAt": time.Now().Unix() + int64(seconds)}})
		say(object{"type": "assistant", "error": "rate_limit", "message": object{"content": []object{{"type": "text", "text": "You've hit your session limit"}}}, "parent_tool_use_id": nil})
		result("You've hit your session limit", true, c.state.Used)
		return false
	case "!later":
		c.turn.Lock()
		c.state.Later = append(c.state.Later, rest)
		c.save()
		c.turn.Unlock()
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
		result(rest, true, c.state.Used)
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
	c.called()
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
