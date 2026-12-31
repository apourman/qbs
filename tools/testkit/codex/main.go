// Command codex stands in for Codex's own in tests: it takes the same arguments, says the same kind
// of lines, and needs no sign-in, network or model.
//
// It is signed in when its home has an auth.json, which login --device-auth makes for the code
// right. One that says "ran out" is refused by every message until app-server is asked to renew it
// where it can be written, and one that says "ran out for good" always. As a worker it does what
// stands in what it is told, on lines that start with !, in the words of the stand-in for claude:
//
//	!run <command>    runs it with sh in the copy of the project
//	!say <text>       says it
//	!report <json>    leaves that as its report
//	!hear             waits for the next message, and does what that says
//	!wait             waits until somebody ends it
//	!limit <seconds>  says that the plan's limit is reached, for so long, and ends the turn
//	!fail <text>      ends the turn as Codex does when it cannot go on
//	!recall           says how many messages it had in this conversation
//	!die              ends without a word
//
// Every !run and every turn costs the same made-up tokens.
package main

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"fmt"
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
	_ = json.NewEncoder(os.Stdout).Encode(line)
}

func fail(why ...any) {
	fmt.Fprintln(os.Stderr, why...)
	os.Exit(1)
}

func main() {
	signIn := filepath.Join(os.Getenv("CODEX_HOME"), "auth.json")
	switch args := os.Args[1:]; {
	case slices.Equal(args, []string{"login", "status"}):
		if _, err := os.Stat(signIn); err != nil {
			fail("Not logged in")
		}
	case slices.Equal(args, []string{"login", "--device-auth"}):
		fmt.Print("Open https://codex.example/device and type RIGHT there. Did you? ")
		var code string
		if _, _ = fmt.Scanln(&code); code != "right" {
			fail("Nobody did.")
		}
		if err := os.WriteFile(signIn, []byte("fresh"), 0o600); err != nil {
			fail(err)
		}
		fmt.Println("Successfully logged in")
	case len(args) > 0 && args[0] == "app-server" && slices.Contains(args, "features.apps=false") && slices.Contains(args, "features.plugins=false"):
		(&server{signIn: signIn, heard: make(chan message, 100)}).serve()
	default:
		fail("unexpected: codex", strings.Join(args, " "))
	}
}

type message struct{ text, mark string }

type server struct {
	signIn string
	thread string
	// kept is the file of the conversation, which says on each line what it was told.
	kept  string
	model string
	heard chan message

	mu sync.Mutex
	// turn is the one that it is at, or "", and waits what was said for it.
	turn  string
	total struct{ in, cached, out int }
}

func (s *server) serve() {
	go func() {
		for told := range s.heard {
			s.do(told)
		}
	}()
	asked := bufio.NewScanner(os.Stdin)
	asked.Buffer(nil, 64<<20)
	for asked.Scan() {
		var line struct {
			ID     *int
			Method string
			Params struct {
				ThreadID, Cwd, ApprovalPolicy, Sandbox, Model string
				ClientUserMessageID                           string
				RefreshToken                                  bool
				Input                                         []struct{ Text string }
			}
		}
		if err := json.Unmarshal(asked.Bytes(), &line); err != nil {
			fail("this is not what Codex takes: " + asked.Text())
		}
		if line.ID == nil {
			continue
		}
		result, wrong := object{}, ""
		switch params := line.Params; line.Method {
		case "initialize":
		case "account/read":
			// A real one ends the sign-in when it renews one that it cannot keep.
			if data, _ := os.ReadFile(s.signIn); params.RefreshToken && string(data) == "ran out" {
				if at, err := filepath.EvalSymlinks(s.signIn); err != nil || os.WriteFile(at, []byte("fresh"), 0o600) != nil {
					fail("the sign-in cannot be written")
				}
			}
		case "thread/start", "thread/resume":
			if params.ApprovalPolicy != "never" || params.Sandbox != "danger-full-access" || params.Cwd == "" {
				fail("unexpected: a worker with", asked.Text())
			}
			wrong = s.open(params.ThreadID, params.Model)
			result = object{"thread": object{"id": s.thread}, "model": s.model, "reasoningEffort": "medium"}
		case "turn/start":
			result = object{"turn": object{"id": s.tell(message{params.Input[0].Text, params.ClientUserMessageID})}}
		default:
			wrong = "unknown method " + line.Method
		}
		if wrong != "" {
			say(object{"id": *line.ID, "error": object{"code": -32600, "message": wrong}})
			continue
		}
		say(object{"id": *line.ID, "result": result})
		if line.Method == "thread/resume" {
			s.used(0) // what it had counted
		}
	}
}

func (s *server) open(id, model string) (wrong string) {
	folder := filepath.Join(os.Getenv("CODEX_HOME"), "sessions")
	s.thread, s.model = id, model
	if id == "" {
		s.thread = rand.Text()
	}
	s.kept = filepath.Join(folder, s.thread+".jsonl")
	data, err := os.ReadFile(s.kept)
	if id != "" && err != nil {
		return "no rollout found for thread id " + id
	}
	if model == "" {
		s.model = "gpt-6.3-astra"
	}
	s.total.in = strings.Count(string(data), "\n") * 9500 // of earlier runs, about
	return ""
}

// tell takes a message, which begins a turn or adds to the one that there is, and returns that one.
func (s *server) tell(told message) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turn == "" {
		s.turn = rand.Text()
	}
	s.heard <- told
	return s.turn
}

func (s *server) notify(method string, params object) {
	params["threadId"] = s.thread
	say(object{"method": method, "params": params})
}

func (s *server) item(kind string, item object) { s.notify("item/"+kind, object{"item": item}) }

// used counts calls to the model.
func (s *server) used(calls int) {
	s.mu.Lock()
	s.total.in, s.total.cached, s.total.out = s.total.in+calls*9500, s.total.cached+calls*8000, s.total.out+calls*500
	total := object{"inputTokens": s.total.in, "cachedInputTokens": s.total.cached, "cacheWriteInputTokens": 300 * (s.total.out / 500), "outputTokens": s.total.out}
	s.mu.Unlock()
	s.notify("thread/tokenUsage/updated", object{"tokenUsage": object{"total": total}})
}

// took says that a message is being worked on from now, and keeps it.
func (s *server) took(told message) {
	file, err := os.OpenFile(s.kept, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		defer file.Close()
		err = json.NewEncoder(file).Encode(told.text)
	}
	if err != nil {
		fail(err)
	}
	s.item("started", object{"type": "userMessage", "clientId": told.mark, "content": []object{{"type": "text", "text": told.text}}})
}

// end ends the turn, unless there is more to do in it.
func (s *server) end(status string, wrong object) {
	s.used(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if status == "completed" && len(s.heard) > 0 {
		return
	}
	ended := s.turn
	s.turn = ""
	s.notify("turn/completed", object{"turn": object{"id": ended, "status": status, "error": wrong}})
}

func (s *server) says(text string) { s.item("completed", object{"type": "agentMessage", "text": text}) }

func (s *server) do(told message) {
	s.took(told)
	lines := strings.Split(told.text, "\n")
	if data, _ := os.ReadFile(s.signIn); strings.HasPrefix(string(data), "ran out") {
		nowhere := os.Getenv("CODEX_REFRESH_TOKEN_URL_OVERRIDE")
		if nowhere == "" {
			fail("it renewed a sign-in that it cannot keep")
		}
		s.end("failed", object{"message": "error sending request for url (" + nowhere + ")", "codexErrorInfo": "other", "additionalDetails": nil})
		return
	}
	if told.mark == "go-on" { // it does what it was told before
		var before string
		data, _ := os.ReadFile(s.kept)
		all := strings.Split(strings.TrimSpace(string(data)), "\n")
		_ = json.Unmarshal([]byte(all[len(all)-2]), &before)
		lines = strings.Split(before, "\n")
	}
	for _, line := range lines {
		if !s.line(strings.TrimSpace(line)) {
			return
		}
	}
	s.end("completed", nil)
}

// line does one, and says whether there is to be another.
func (s *server) line(line string) bool {
	switch what, rest, _ := strings.Cut(line, " "); what {
	case "!run":
		s.item("started", object{"type": "commandExecution", "command": "/bin/bash -lc '" + rest + "'", "commandActions": []object{{"type": "unknown", "command": rest}}})
		if said, err := exec.Command("sh", "-c", rest).CombinedOutput(); err != nil {
			fail(rest, err, string(said))
		}
		s.item("completed", object{"type": "commandExecution", "command": rest})
		s.used(1)
	case "!say":
		s.says(rest)
	case "!report":
		home, _ := os.UserHomeDir()
		if err := os.WriteFile(filepath.Join(home, "report.json"), []byte(rest), 0o644); err != nil {
			fail(err)
		}
	case "!hear":
		told := <-s.heard
		s.took(told)
		for line := range strings.SplitSeq(told.text, "\n") {
			if !s.line(strings.TrimSpace(line)) {
				return false
			}
		}
	case "!wait":
		for parent, until := os.Getppid(), time.Now().Add(time.Minute); os.Getppid() == parent && time.Now().Before(until); {
			time.Sleep(20 * time.Millisecond)
		}
		fail("Nobody ended it.")
	case "!limit":
		seconds, _ := strconv.Atoi(rest)
		s.notify("account/rateLimits/updated", object{"rateLimits": object{"primary": object{"usedPercent": 100, "resetsAt": time.Now().Unix() + int64(seconds)}, "secondary": nil, "planType": "plus"}})
		s.end("failed", object{"message": "You've hit your usage limit.", "codexErrorInfo": "usageLimitExceeded"})
		return false
	case "!fail":
		s.end("failed", object{"message": rest, "codexErrorInfo": object{"httpConnectionFailed": object{"httpStatusCode": 500}}})
		return false
	case "!recall":
		data, _ := os.ReadFile(s.kept)
		s.says(fmt.Sprintf("I was told %d things.", strings.Count(string(data), "\n")))
	case "!die":
		fail("it broke")
	}
	return true
}
