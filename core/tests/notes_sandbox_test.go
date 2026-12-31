package tests

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	desks "github.com/apourman/qbs/app/lanes/presentation"
	agentfiles "github.com/apourman/qbs/core/agents/data"
	agents "github.com/apourman/qbs/core/agents/domain"
	backlogfiles "github.com/apourman/qbs/core/backlog/data"
	backlog "github.com/apourman/qbs/core/backlog/usecases"
	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	notefiles "github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// linux is the qbs for sandboxes. It implements lanefiles.Program.
type linux []byte

func (l linux) Read(string) ([]byte, string, error) { return l, "", nil }

type nothingTooBig struct{}

func (nothingTooBig) Execute(lanes.Project) ([]string, error) { return nil, nil }

// roomsIn returns the sandboxes of workers of a user whose folder is home, with the packaged skills.
func roomsIn(home string, sandboxes shared.Sandboxes, size shared.SandboxSize, program []byte) lanefiles.Rooms {
	disk := notefiles.Disk{Home: home, NotesFolders: func() ([]string, error) { return []string{filepath.Join(home, "notes")}, nil }}
	return lanefiles.Rooms{
		Sandboxes: sandboxes, SignIns: lanefiles.SignIns{Dir: filepath.Join(home, "sign-ins")}, Size: func() (shared.SandboxSize, error) { return size, nil },
		Notes: lanefiles.Notes{FindNotes: notes.NewFindNotesUseCase(disk), KeepNotes: nothingTooBig{}, Home: home, Spare: filepath.Join(home, "spare")},
		Kit: lanefiles.Kit{
			Dir: filepath.Join(home, "kit"), Shipped: os.DirFS(filepath.Join("..", "..", ".agents", "skills")), Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"), OpenCode: filepath.Join(home, ".config", "opencode"),
			Skills: func() ([]string, error) { return nil, nil }, Program: linux(program), Laying: &sync.Mutex{},
			Usual: func() (map[string][]byte, error) {
				usual := map[string][]byte{}
				catalog, err := agentfiles.BuiltinCatalog{}.Load()
				if err != nil {
					return nil, err
				}
				for _, harness := range []agents.Harness{agents.Claude, agents.Codex} {
					helpers, err := agents.Generate(catalog, harness)
					if err != nil {
						return nil, err
					}
					for _, helper := range helpers {
						usual[helper.Path] = helper.Data
					}
				}
				return usual, nil
			},
		},
	}
}

func deskOf(items string) desks.Desk {
	store := backlogfiles.Store{Dir: items}
	return desks.Desk{ListItems: backlog.NewListItemsUseCase(store), SaveWorkersItem: backlog.NewSaveWorkersItemUseCase(store)}
}

// api answers the real claude in place of a model, and keeps what it was sent.
const api = `import http.server, json
sent = 0
class Model(http.server.BaseHTTPRequestHandler):
    def log_message(self, *said): pass
    def do_HEAD(self): self.send_response(200); self.end_headers()
    def do_GET(self): self.send_response(404); self.end_headers()
    def do_POST(self):
        global sent
        sent += 1
        open(f"/tmp/sent-{sent}.json", "wb").write(self.rfile.read(int(self.headers.get("content-length", 0))))
        self.send_response(200); self.send_header("content-type", "text/event-stream"); self.end_headers()
        for event in [
            {"type": "message_start", "message": {"id": "m", "type": "message", "role": "assistant", "model": "stand-in", "content": [], "stop_reason": None, "usage": {"input_tokens": 1, "output_tokens": 1}}},
            {"type": "content_block_start", "index": 0, "content_block": {"type": "text", "text": ""}},
            {"type": "content_block_delta", "index": 0, "delta": {"type": "text_delta", "text": "Done."}},
            {"type": "content_block_stop", "index": 0},
            {"type": "message_delta", "delta": {"stop_reason": "end_turn"}, "usage": {"output_tokens": 1}},
            {"type": "message_stop"},
        ]:
            self.wfile.write(f"event: {event['type']}\ndata: {json.dumps(event)}\n\n".encode())
http.server.ThreadingHTTPServer(("127.0.0.1", 8099), Model).serve_forever()
`

// aWorkersNotesInARealSandbox looks at what a worker has beside the code: its project's notes,
// the skills, the instructions and qbs. Whoever is in there is its administrator.
func aWorkersNotesInARealSandbox(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize) {
	ctx, over := context.WithCancel(ctx)
	defer over()
	home := t.TempDir()
	at := func(name string) string { return filepath.Join(home, filepath.FromSlash(name)) }
	for name, text := range map[string]string{
		"notes/harbor/project.md":             "---\ncode: ~/repos/harbor\nnotes: here\n---\n",
		"notes/harbor/backlog/items/001-a.md": "---\ntitle: Add a crane\nstatus: doing\n---\n\nTall.\n",
		"notes/harbor/specs/crane/spec.md":    "The crane is tall.",
		"notes/harbor/memory/MEMORY.md":       "- The cranes are MEMORYMARK blue",
		"notes/airport/project.md":            "---\ncode: ~/repos/airport\nnotes: here\n---\n",
		"notes/airport/specs/secret.md":       "SECRETMARK",
		"repos/harbor/main.txt":               "one\n",
		".claude/CLAUDE.md":                   "OWNMARK Be kind.",
		".claude/.credentials.json":           "SECRETMARK",
	} {
		if err := os.MkdirAll(filepath.Dir(at(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Another project's notes, by a link in this one's. A junction needs no permission on Windows.
	if runtime.GOOS == "windows" {
		if said, err := exec.Command("cmd", "/c", "mklink", "/J", at("notes/harbor/specs/other"), at("notes/airport/specs")).CombinedOutput(); err != nil {
			t.Fatalf("%s, %v", said, err)
		}
	} else if err := os.Symlink(at("notes/airport/specs"), at("notes/harbor/specs/other")); err != nil {
		t.Fatal(err)
	}
	built := filepath.Join(t.TempDir(), "qbs")
	build := exec.Command("go", "build", "-o", built, "github.com/apourman/qbs/cli/cmd/qbs")
	build.Env = append(os.Environ(), "GOOS=linux", "CGO_ENABLED=0")
	if said, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%s, %v", said, err)
	}
	program, err := os.ReadFile(built)
	if err != nil {
		t.Fatal(err)
	}

	project := lanes.Project{Name: "harbor", Code: at("repos/harbor")}
	rooms, name := roomsIn(home, sandboxes, size, program), project.Sandbox(1)
	t.Cleanup(func() {
		if err := rooms.Remove(context.Background(), name); err != nil {
			t.Error(err)
		}
	})
	began := time.Now()
	given, err := rooms.Open(ctx, project, "Claude", name)
	if err != nil || len(given.Lacks) != 0 || given.Memory == "" {
		t.Fatalf("it was given %+v, %v", given, err)
	}
	t.Logf("a sandbox with the notes and the kit took %.1f s", time.Since(began).Seconds())
	go rooms.Answer(ctx, name, deskOf(at("notes/harbor/backlog/items")).For(project, lanes.Worker{Item: "001-a"}))
	run := func(administrator bool, script string) string {
		t.Helper()
		var said bytes.Buffer
		if err := sandboxes.Run(ctx, name, shared.SandboxCommand{Args: []string{"bash", "-c", script}, Administrator: administrator, Out: &said, Err: &said}); err != nil {
			t.Errorf("%s: %v: %s", script, err, &said)
		}
		return strings.TrimSpace(said.String())
	}
	inside := func(script string) string { t.Helper(); return run(false, script) }
	inside("git init -q ~/project")

	// It reads and writes them where qbs says.
	if said := inside(`cd ~/project && cat "$(qbs notes specs)/crane/spec.md"`); said != "The crane is tall." {
		t.Errorf("the spec says %q", said)
	}
	began = time.Now()
	inside(`cd ~/project && mkdir -p "$(qbs notes research)/crane" && seq 2000 >"$(qbs notes research)/crane/height.md"`)
	if got, err := os.ReadFile(at("notes/harbor/research/crane/height.md")); err != nil || strings.Count(string(got), "\n") != 2000 {
		t.Errorf("%.1f s after it was written, the note has %d lines, %v", time.Since(began).Seconds(), strings.Count(string(got), "\n"), err)
	}
	if err := os.WriteFile(at("notes/harbor/research/later.md"), []byte("later"), 0o600); err != nil {
		t.Fatal(err)
	}
	if said := inside(`cat ~/qbs-notes/project/research/later.md`); said != "later" {
		t.Errorf("a note that came later says %q", said)
	}

	// Of another project it sees nothing, whichever way it looks.
	if said := run(true, `cat /home/worker/qbs-notes/project/specs/other/secret.md 2>/dev/null; grep -rs SECRETMARK /home/worker /qbs-kit /sign-in /mnt /media; true`); strings.Contains(said, "SECRETMARK") {
		t.Errorf("it reads what is not its project's: %s", said)
	}

	// The backlog and the kit stay as they are, whatever its administrator does.
	run(true, `for shared in /home/worker/qbs-notes/project/backlog /qbs-kit; do
		mount -o remount,rw $shared
		again=$(mktemp -d); mount -t virtiofs "$(findmnt -no SOURCE $shared)" $again
		for at in $shared $again; do
			echo changed >$at/new; echo changed >$at/items/001-a.md; echo changed >$at/CLAUDE.md; echo changed >$at/bin/qbs; mv $at/items $at/gone; chmod 777 $at/CLAUDE.md
		done
	done 2>/dev/null; true`)
	for name, want := range map[string]string{
		"notes/harbor/backlog/items/001-a.md": "---\ntitle: Add a crane\nstatus: doing\n---\n\nTall.\n", "kit/CLAUDE.md": "OWNMARK Be kind.",
		"kit/bin/qbs": string(program), "notes/harbor/backlog/new": "", "kit/new": "",
	} {
		if got, _ := os.ReadFile(at(name)); string(got) != want {
			t.Errorf("%s was changed from inside, to %d bytes", name, len(got))
		}
	}

	// It logs an item by asking, and finishes none.
	if said := inside(`cd ~/project && qbs backlog new "Paint the crane"`); said != "/home/worker/qbs-notes/project/backlog/items/002-paint-the-crane.md" {
		t.Errorf("a new item is at %q", said)
	}
	inside(`cd ~/project && printf -- '---\ntitle: Paint the crane\nkind: polish\n---\n\nRed.\n' >~/text && qbs backlog write 002 ~/text && cat "$(qbs notes backlog)/items/002-paint-the-crane.md"`)
	inside(`cd ~/project && printf -- '---\ntitle: Add a crane\nstatus: done\n---\n\nTall.\n' >~/done && ! qbs backlog write 001 ~/done`)
	for name, want := range map[string]string{"001-a": "status: doing", "002-paint-the-crane": "kind: polish\narea: \nstatus: open"} {
		if got, err := os.ReadFile(at("notes/harbor/backlog/items/" + name + ".md")); err != nil || !strings.Contains(string(got), want) {
			t.Errorf("%s says %q, %v", name, got, err)
		}
	}

	// Every skill that fits is there and its programs run, those for a shell and for Python.
	skills, err := fs.Glob(rooms.Kit.Shipped, "*/SKILL.md")
	if err != nil || len(skills) < 30 {
		t.Fatalf("the packaged skills are %v, %v", skills, err)
	}
	there := inside("cd /qbs-kit/.claude/skills && ls")
	for _, file := range skills {
		skill := filepath.ToSlash(filepath.Dir(file))
		if has := strings.Contains("\n"+there+"\n", "\n"+skill+"\n"); has != (lanes.Unfit[skill] == "") {
			t.Errorf("that the skill %s is inside is %v", skill, has)
		}
	}
	inside(`set -e; for script in $(find /qbs-kit/.claude/skills -name '*.sh'); do bash -n $script; done; for script in $(find /qbs-kit/.claude/skills -name '*.py'); do python3 -c 'import ast, sys; ast.parse(open(sys.argv[1]).read())' $script; done`)
	inside(`python3 /qbs-kit/.claude/skills/reddit-research/scripts/test_reddit.py`)
	inside(`cd ~/project && mkdir -p docs/adr && printf '# Project structure\n\nReserved: \x60docs/\x60.\n\n%sstructure\npackage crane/\nallow *.md docs\n%s\n' '` + "```" + `' '` + "```" + `' >docs/adr/0001-project-structure.md && sh /qbs-kit/.claude/skills/project-structure/check-structure.sh`)
	if said := inside(`cd ~/project && touch stray.txt && sh /qbs-kit/.claude/skills/project-structure/check-structure.sh 2>&1; true`); !strings.Contains(said, "stray.txt") {
		t.Errorf("the check of the structure says %q", said)
	}

	// Claude's own command takes all of it, and remembers in the notes.
	inside("cat >/tmp/api.py <<'END'\n" + api + "END\nsetsid python3 /tmp/api.py >/dev/null 2>&1 & sleep 1")
	run(true, `claude=$(readlink -f /usr/local/bin/claude) && printf '#!/bin/sh\nexport ANTHROPIC_BASE_URL=http://127.0.0.1:8099 ANTHROPIC_API_KEY=made-up\nexec %s "$@"\n' "$claude" >/usr/local/bin/claude.new && chmod 755 /usr/local/bin/claude.new && mv /usr/local/bin/claude.new /usr/local/bin/claude`)
	first := true
	working, enough := context.WithTimeout(ctx, 2*time.Minute)
	defer enough()
	err = lanefiles.Claude{Sandboxes: sandboxes, SignIns: rooms.SignIns}.Work(working, name, lanes.Talk{
		Memory: given.Memory, Heard: func(lanes.Heard) {}, Listen: func() (string, bool) { defer func() { first = false }(); return "Say hello.", first },
	})
	if err != nil {
		t.Fatal("Claude: ", err)
	}
	for mark, what := range map[string]string{
		"OWNMARK": "the user's instructions", "In a worker's sandbox": "what is different in a sandbox", "MEMORYMARK": "what it remembers",
		"reddit-research": "the skills", "review-standards": "the helper agents", lanes.Notes + "/memory": "where it remembers",
	} {
		if inside(`grep -lF "`+mark+`" /tmp/sent-*.json || true`) == "" {
			t.Errorf("Claude does not tell the model %s", what)
		}
	}
	if strings.Contains(inside(`cat /tmp/sent-*.json`), "- ship-staged:") {
		t.Error("Claude offers a skill that does not fit")
	}

	// Closed and opened again, it is the same sandbox.
	inside("touch ~/kept")
	if err := rooms.Close(ctx, name); err != nil {
		t.Fatal(err)
	}
	if _, err := rooms.Open(ctx, project, "Claude", name); err != nil {
		t.Fatal(err)
	}
	inside("test -f ~/kept")
}
