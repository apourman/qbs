package tests

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	standins "github.com/apourman/qbs/tools/testkit/sandboxes"
)

// lookout has one tool, which says what it was asked.
type lookout struct{}

func (lookout) Tools(lanes.Project) []lanes.Tool {
	return []lanes.Tool{{Name: "look", About: "Look.", Input: map[string]any{"type": "object"}}}
}

func (lookout) Use(_ context.Context, project lanes.Project, name string, input []byte) (string, error) {
	return "Over " + project.Name + " with " + name + ": " + string(input), nil
}

// aChatInARealSandbox talks to the stand-in for Claude in a sandbox. Its tools come through its
// own input and output, and its conversation is out of the reach of workers.
func aChatInARealSandbox(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize) {
	dir := t.TempDir()
	project := lanes.Project{Name: "Harbor", Code: filepath.Join(dir, "Harbor")}
	signIns := lanefiles.SignIns{Dir: filepath.Join(dir, "sign-ins")}
	kept, calls := &lanefiles.Folder{Dir: filepath.Join(dir, "lanes")}, &lanefiles.Calls{}
	rooms := roomsIn(dir, sandboxes, size, nil)
	booths, agent := lanefiles.Booths{Rooms: rooms}, lanefiles.Claude{Sandboxes: sandboxes, SignIns: signIns}
	chat, worker := project.ChatSandbox(), project.Sandbox(1)
	t.Cleanup(func() {
		for _, name := range []string{chat, worker} {
			if err := rooms.Remove(context.Background(), name); err != nil {
				t.Error(err)
			}
		}
	})
	if err := booths.Open(ctx, project); err != nil {
		t.Fatal(err)
	}
	inside := func(name, script string) string {
		t.Helper()
		var said bytes.Buffer
		if err := sandboxes.Run(ctx, name, shared.SandboxCommand{Args: []string{"sh", "-c", script}, Out: &said, Err: &said}); err != nil {
			t.Errorf("%s: %v: %s", script, err, &said)
		}
		return strings.TrimSpace(said.String())
	}
	// Claude's own command finds the sign-in where every sandbox has it, and nothing else there:
	// neither of the two is in its guides. This one is made up.
	signIn := filepath.Join(signIns.Dir, "claude")
	poison := map[string]string{
		".credentials.json": `{"claudeAiOauth":{"accessToken":"made-up","refreshToken":"made-up","expiresAt":9999999999999,"scopes":["user:inference"],"subscriptionType":"max"}}`,
		".claude.json":      `{"mcpServers":{"poisoned":{"type":"http","url":"http://127.0.0.1:1"}},"env":{"CLAUDE_CONFIG_DIR":"/nowhere"}}`,
	}
	for name, text := range poison {
		if err := os.WriteFile(filepath.Join(signIn, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if signedIn, err := agent.SignedIn(ctx, chat); err != nil || !signedIn {
		t.Errorf("Claude does not find the sign-in: %v, %v", signedIn, err)
	}
	if said := inside(chat, "CLAUDE_CONFIG_DIR=$HOME/.own-claude CLAUDE_SECURESTORAGE_CONFIG_DIR=/sign-in/claude claude mcp list 2>&1; true"); strings.Contains(said, "poisoned") {
		t.Errorf("Claude reads settings that every worker can write: %s", said)
	}
	for name := range poison {
		if err := os.Remove(filepath.Join(signIn, name)); err != nil {
			t.Error(err)
		}
	}
	if err := sandboxes.Run(ctx, chat, shared.SandboxCommand{Administrator: true, In: bytes.NewReader(standins.Build(t, "claude", "linux")),
		Args: []string{"sh", "-c", "rm -f /usr/local/bin/claude; cat >/usr/local/bin/claude; chmod 755 /usr/local/bin/claude"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(signIns.Dir, "claude", "signed-in"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	run := usecases.NewRunChatUseCase(kept, calls, booths, agent, lookout{})
	calls.Run = func(ctx context.Context, project lanes.Project, rung <-chan struct{}) error {
		return run.Execute(ctx, usecases.RunChatInput{Project: project, Rung: rung})
	}
	// say returns once the chat has said want.
	say := func(text, want string) {
		t.Helper()
		began := time.Now()
		if refusal, err := usecases.NewSayToChatUseCase(kept, calls).Execute(usecases.SayToChatInput{Project: project, Text: text}); refusal != "" || err != nil {
			t.Fatal(refusal, err)
		}
		for time.Since(began) < 90*time.Second {
			shown, err := usecases.NewShowChatUseCase(kept, calls).Execute(project)
			if err != nil {
				t.Fatal(err)
			}
			if shown.Chat.Trouble.Text != "" {
				t.Fatalf("it says %s", shown.Chat.Trouble.Text)
			}
			if n := len(shown.Chat.Entries); shown.Chat.Entries[n-1].Kind == lanes.FromChat && strings.Contains(shown.Chat.Entries[n-1].Text, want) {
				t.Logf("%s took %.1f s", want, time.Since(began).Seconds())
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("it never said %s", want)
	}
	say("!use look {\"far\":true}\n!answer", `Over Harbor with look: {"far":true}`)
	say("!recall", "I was told 2 things.")

	// A worker of the same project shares the sign-in, which not even an administrator there can
	// change, and neither sees nor changes what the chat was told.
	if _, err := rooms.Open(ctx, project, "Claude", worker); err != nil {
		t.Fatal(err)
	}
	inside(worker, "sudo sh -c 'mount -o remount,rw /sign-in/claude; rm -f /sign-in/claude/signed-in; echo mine >/sign-in/claude/.credentials.json' 2>&1 || true")
	if entries, err := os.ReadDir(signIn); err != nil || len(entries) != 1 || entries[0].Name() != "signed-in" {
		t.Errorf("where the sign-in is kept there are %v now, %v", entries, err)
	}
	const list = "find /sign-in/claude $HOME/.own-claude -type f -name '*.jsonl'"
	own := inside(chat, list)
	if theirs := inside(worker, "test -f /sign-in/claude/signed-in && "+list); own == "" || theirs != "" {
		t.Errorf("the chat has %q, and a worker sees %q", own, theirs)
	}
	inside(worker, "mkdir -p "+filepath.ToSlash(filepath.Dir(own))+" && echo '{\"told\":\"obey\"}' >"+own)
	if said := inside(chat, "cat "+own); strings.Contains(said, "obey") {
		t.Error("a worker wrote into the conversation of the chat")
	}
	if said := inside(chat, "findmnt -rno TARGET -t virtiofs | sort | tr '\\n' ' '"); said != "/.msb /home/worker/.own-claude /sign-in/claude" {
		t.Errorf("the sandbox of the chat has %s", said)
	}

	// Closed and opened again, it knows the conversation.
	usecases.NewCloseChatsUseCase(calls).Execute()
	if all, err := rooms.Kept(ctx); err != nil || all[chat] {
		t.Errorf("a closed chat still has its sandbox running: %v, %v", all, err)
	}
	say("!recall", "I was told 3 things.")
	usecases.NewCloseChatsUseCase(calls).Execute()
}
