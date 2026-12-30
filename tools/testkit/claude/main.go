// Command claude stands in for Claude's own in tests: it takes the same arguments, says the
// same kind of lines, and needs no sign-in, network or model.
//
// It is signed in when the folder that keeps its sign-in has a file called signed-in, which
// auth login makes. What it does as a worker stands in the task, on lines that start with !:
//
//	!run <command>    runs it with sh in the copy of the project
//	!say <text>       says it
//	!report <json>    leaves that as its report
//	!wait             waits until somebody ends it
//	!fail <text>      ends as Claude does when it cannot go on
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type object = map[string]any

func say(line object) { _ = json.NewEncoder(os.Stdout).Encode(line) }

func did(part object) {
	say(object{"type": "assistant", "message": object{"content": []object{part}}, "parent_tool_use_id": nil, "session_id": "stand-in"})
}

func end(text string, bad bool) {
	say(object{"type": "result", "subtype": "success", "is_error": bad, "result": text, "session_id": "stand-in"})
	if bad {
		os.Exit(1)
	}
}

func main() {
	// What qbs says about which settings to read comes first, and is all there.
	args, found := strings.CutPrefix(strings.Join(os.Args[1:], "\x00"), "--setting-sources\x00project,local\x00--strict-mcp-config\x00")
	if !found {
		fmt.Fprintln(os.Stderr, "unexpected: claude without the settings it may read", os.Args[1:])
		os.Exit(2)
	}
	words := strings.Split(args, "\x00")
	mark := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "signed-in")
	_, err := os.Stat(mark)
	signedIn := err == nil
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
	case slices.Contains(words, "-p") && slices.Contains(words, "stream-json") && slices.Contains(words, "--verbose"):
		if !signedIn {
			end("Not logged in · Please run /login", true)
		}
		work()
	default:
		fmt.Fprintln(os.Stderr, "unexpected: claude", command)
		os.Exit(2)
	}
}

func work() {
	task, _ := io.ReadAll(os.Stdin)
	say(object{"type": "system", "subtype": "init", "session_id": "stand-in", "model": "stand-in"})
	for line := range strings.Lines(string(task)) {
		what, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch what {
		case "!run":
			did(object{"type": "tool_use", "name": "Bash", "input": object{"command": rest}})
			if said, err := exec.Command("sh", "-c", rest).CombinedOutput(); err != nil {
				end(fmt.Sprintf("%s: %v: %s", rest, err, said), true)
			}
		case "!say":
			did(object{"type": "text", "text": rest})
		case "!report":
			home, _ := os.UserHomeDir()
			if err := os.WriteFile(filepath.Join(home, "report.json"), []byte(rest), 0o644); err != nil {
				end(err.Error(), true)
			}
		case "!wait":
			for parent, until := os.Getppid(), time.Now().Add(time.Minute); os.Getppid() == parent && time.Now().Before(until); {
				time.Sleep(20 * time.Millisecond)
			}
			end("Nobody ended it.", true)
		case "!fail":
			end(rest, true)
		}
	}
	end("Done.", false)
}
