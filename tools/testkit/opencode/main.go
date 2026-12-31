// Command opencode stands in for OpenCode's own in tests: it takes the same arguments, says the same
// kind of lines, and needs no network or model.
//
// Each run is one turn and ends with it. What it does stands in what it is told, on lines that start
// with !, in the words of the stand-in for claude:
//
//	!run <command>  runs it with sh in the copy of the project
//	!say <text>     says it
//	!report <json>  leaves that as its report
//	!wait           waits until somebody ends it
//	!fail <text>    says that its model did not answer
//	!recall         says how many messages it had in this conversation
//	!die            ends without a word
//
// Every !run and every turn costs the same made-up tokens.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type object = map[string]any

func fail(why ...any) {
	fmt.Fprintln(os.Stderr, why...)
	os.Exit(1)
}

func check(err error) {
	if err != nil {
		fail(err)
	}
}

func home(parts ...string) string {
	at, err := os.UserHomeDir()
	check(err)
	return filepath.Join(append([]string{at}, parts...)...)
}

// kept is the file of the conversation called session, which stands for the database.
func kept(session string) string { return home(".local", "share", "opencode", session) }

func main() {
	switch args := os.Args[1:]; {
	case len(args) == 2 && args[0] == "export":
		data, err := os.ReadFile(kept(args[1]))
		check(err)
		fmt.Print(string(data))
	case len(args) == 2 && args[0] == "import":
		data, err := os.ReadFile(args[1])
		check(err)
		keep(strings.TrimSuffix(filepath.Base(args[1]), ".json"), data)
	case len(args) >= 10 && args[8] == "--dir" && os.Getenv("OPENCODE_DISABLE_PROJECT_CONFIG") != "" && strings.HasPrefix(strings.Join(args, " "), "run --format json --auto --title qbs --model opencode/"):
		var config struct {
			Providers    []string `json:"enabled_providers"`
			Small, Share string
		}
		data, err := os.ReadFile(home(".config", "opencode", "opencode.json"))
		check(err)
		check(json.Unmarshal(data, &config))
		if len(config.Providers) != 1 || config.Providers[0] != "opencode" || config.Share != "disabled" || !strings.Contains(string(data), `"small_model": "`+args[7]+`"`) {
			fail("unexpected: it could ask others with", string(data))
		}
		session := "ses_" + fmt.Sprint(time.Now().UnixNano())
		if len(args) == 12 && args[10] == "--session" {
			session = args[11]
			if _, err := os.Stat(kept(session)); err != nil {
				fail("\x1b[91mError: \x1b[0mSession not found")
			}
		}
		told, err := io.ReadAll(os.Stdin)
		check(err)
		turn(session, string(told))
	default:
		fail("unexpected: opencode", strings.Join(args, " "))
	}
}

func keep(session string, data []byte) {
	check(os.MkdirAll(filepath.Dir(kept(session)), 0o700))
	check(os.WriteFile(kept(session), data, 0o600))
}

func turn(session, told string) {
	said := func(kind string, more object) {
		line := object{"type": kind, "timestamp": 0, "sessionID": session}
		for key, value := range more {
			line[key] = value
		}
		_ = json.NewEncoder(os.Stdout).Encode(line)
	}
	used := func() {
		said("step_finish", object{"part": object{"tokens": object{"input": 1200, "output": 400, "reasoning": 100, "cache": object{"read": 8000, "write": 300}}, "cost": 0}})
	}
	before, _ := os.ReadFile(kept(session))
	line, _ := json.Marshal(told)
	keep(session, append(append(before, line...), '\n'))
	said("step_start", object{"part": object{"type": "step-start"}})
	for line := range strings.SplitSeq(told, "\n") {
		switch what, rest, _ := strings.Cut(strings.TrimSpace(line), " "); what {
		case "!run":
			if out, err := exec.Command("sh", "-c", rest).CombinedOutput(); err != nil {
				fail(rest, err, string(out))
			}
			said("tool_use", object{"part": object{"tool": "bash", "state": object{"status": "completed", "input": object{"command": rest}}}})
			used()
		case "!say":
			said("text", object{"part": object{"text": rest}})
		case "!report":
			check(os.WriteFile(home("report.json"), []byte(rest), 0o644))
		case "!wait":
			for parent, until := os.Getppid(), time.Now().Add(time.Minute); os.Getppid() == parent && time.Now().Before(until); {
				time.Sleep(20 * time.Millisecond)
			}
			fail("Nobody ended it.")
		case "!fail":
			said("error", object{"error": object{"name": "APIError", "data": object{"message": rest}}})
			os.Exit(1)
		case "!recall":
			data, _ := os.ReadFile(kept(session))
			said("text", object{"part": object{"text": fmt.Sprintf("I was told %d things.", strings.Count(string(data), "\n"))}})
		case "!die":
			fail("it broke")
		}
	}
	used()
}
