package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// anthropic stands in for Anthropic's servers inside a sandbox, for Claude's own command there.
// It takes only the sign-in called new, hands that out once for the one called old and to whoever
// brings the code made-up, and keeps what it was asked in /tmp/asked.
const anthropic = `cat >/tmp/anthropic.py <<'END'
import http.server, json, ssl
class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self): self.answer(404, {})
    do_HEAD = do_GET
    def answer(self, code, body, kind="application/json"):
        body = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(code); self.send_header("content-type", kind); self.send_header("content-length", str(len(body))); self.end_headers()
        self.wfile.write(body)
    def do_POST(self):
        asked = self.rfile.read(int(self.headers.get("content-length") or 0)).decode()
        path = self.path.split("?")[0]
        with open("/tmp/asked", "a") as file: file.write(path + "\n")
        if path == "/v1/oauth/token":
            asked = json.loads(asked)
            if asked.get("refresh_token") != "old" and asked.get("code") != "made-up": return self.answer(400, {"error": "invalid_grant"})
            return self.answer(200, {"token_type": "Bearer", "access_token": "new", "refresh_token": "newer", "expires_in": 28800, "scope": "user:inference user:profile"})
        if path != "/v1/messages": return self.answer(404, {})
        if self.headers.get("authorization") != "Bearer new":
            return self.answer(401, {"type": "error", "error": {"type": "authentication_error", "message": "OAuth token has expired."}})
        message = {"id": "msg_1", "type": "message", "role": "assistant", "model": "made-up", "content": [], "stop_reason": None, "stop_sequence": None, "usage": {"input_tokens": 1, "output_tokens": 1}}
        events = [{"type": "message_start", "message": message}, {"type": "content_block_start", "index": 0, "content_block": {"type": "text", "text": ""}},
            {"type": "content_block_delta", "index": 0, "delta": {"type": "text_delta", "text": "Good morning."}}, {"type": "content_block_stop", "index": 0},
            {"type": "message_delta", "delta": {"stop_reason": "end_turn", "stop_sequence": None}, "usage": {"output_tokens": 1}}, {"type": "message_stop"}]
        self.answer(200, "".join("event: %s\ndata: %s\n\n" % (event["type"], json.dumps(event)) for event in events).encode(), "text/event-stream")
server = http.server.ThreadingHTTPServer(("127.0.0.1", 443), Handler)
context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain("/tmp/made-up.pem", "/tmp/made-up.key")
server.socket = context.wrap_socket(server.socket, server_side=True)
server.serve_forever()
END
set -e
touch /tmp/asked
openssl req -x509 -newkey rsa:2048 -nodes -keyout /tmp/made-up.key -out /tmp/made-up.pem -days 2 -subj /CN=made-up -addext subjectAltName=DNS:api.anthropic.com,DNS:platform.claude.com 2>/dev/null
echo 127.0.0.1 api.anthropic.com platform.claude.com console.anthropic.com claude.ai >>/etc/hosts
claude=$(readlink -f "$(command -v claude)")
rm -f /usr/local/bin/claude
printf '#!/bin/sh\nNODE_EXTRA_CA_CERTS=/tmp/made-up.pem exec %s "$@"\n' "$claude" >/usr/local/bin/claude
chmod 755 /usr/local/bin/claude
nohup python3 /tmp/anthropic.py >/tmp/anthropic.log 2>&1 &
for i in $(seq 600); do curl -s --cacert /tmp/made-up.pem https://api.anthropic.com/ >/dev/null && exit; sleep 0.1; done
cat /tmp/anthropic.log; exit 1`

// answered are sandboxes that begin with a stand-in for an agent's servers, such as that one.
type answered struct {
	shared.Sandboxes
	by string
}

func (a answered) Start(ctx context.Context, sandbox shared.Sandbox) error {
	if err := a.Sandboxes.Start(ctx, sandbox); err != nil {
		return err
	}
	var said bytes.Buffer
	if err := a.Run(ctx, sandbox.Name, shared.SandboxCommand{Administrator: true, Args: []string{"bash", "-c", a.by}, Out: &said, Err: &said}); err != nil {
		return fmt.Errorf("%w: %s", err, &said)
	}
	return nil
}

// aSignInByLink signs in as somebody on qbs's page does, with a made-up answer of Claude's maker.
// That Claude opens the BROWSER it is told of, with an address that leads back to a port of its
// own, is in none of its guides.
func aSignInByLink(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize) {
	dir := t.TempDir()
	sandboxes = answered{sandboxes, anthropic}
	rooms, kept := roomsIn(dir, sandboxes, size, nil), &lanefiles.Folder{Dir: filepath.Join(dir, "lanes")}
	agent := lanefiles.Claude{Sandboxes: sandboxes, SignIns: rooms.SignIns}
	began, answer := time.Now(), make(chan string, 1)
	signedIn, err := workers.NewSignInToAgentUseCase(kept, rooms, agent).Execute(ctx, workers.SignInToAgentInput{ShowLink: func(link string) {
		t.Logf("the link came after %.1f s", time.Since(began).Seconds())
		go func() { answer <- approve(ctx, link) }()
	}})
	said := ""
	select {
	case said = <-answer:
	case <-time.After(machine.Patience): // no link came
	}
	if !signedIn || err != nil || !strings.HasPrefix(said, "302 https://platform.claude.com/") {
		t.Fatalf("signed in: %v, %v, and the browser got %q", signedIn, err, said)
	}
	t.Logf("signing in took %.1f s", time.Since(began).Seconds())
	if data, err := os.ReadFile(filepath.Join(rooms.SignIns.Dir, "claude", ".credentials.json")); err != nil || !strings.Contains(string(data), `"accessToken":"new"`) {
		t.Errorf("the sign-in was not kept: %v", err)
	}
	if shown, err := workers.NewShowSignInUseCase(kept, agent).Execute(); err != nil || shown.At.Before(began) {
		t.Errorf("qbs says %+v, %v", shown, err)
	}
	if there, err := rooms.Kept(ctx); err != nil || len(there) != 0 && there["qbs-sign-in"] {
		t.Errorf("the sandbox goes on: %v, %v", there, err)
	}
}

// approve is the browser of somebody who signs in at link: its maker sends it back to the command.
func approve(ctx context.Context, link string) string {
	at, err := url.Parse(link)
	if err != nil {
		return err.Error()
	}
	back := at.Query().Get("redirect_uri") + "?" + url.Values{"code": {"made-up"}, "state": {at.Query().Get("state")}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, back, nil)
	if err != nil {
		return err.Error()
	}
	stays := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var resp *http.Response
	if !machine.Until(func() bool { resp, err = stays.Do(req); return err == nil }) {
		return err.Error()
	}
	resp.Body.Close()
	return fmt.Sprint(resp.StatusCode, " ", resp.Header.Get("Location"))
}

// aSignInThatRunsOut has Claude's own command meet a sign-in that ran out, a made-up one. That it
// leaves one alone that it cannot write, renews one that it can, and sees a new one while it runs
// is in none of its guides, and what renews a sign-in works once.
func aSignInThatRunsOut(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize) {
	old := fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"old","refreshToken":"old","expiresAt":%d,"scopes":["user:inference","user:profile"],"subscriptionType":"max"}}`, time.Now().Add(-time.Minute).UnixMilli())
	kept := renewed(ctx, t, answered{sandboxes, anthropic}, size, ".credentials.json", map[string]string{".credentials.json": old})
	var now struct {
		SignIn struct{ AccessToken, RefreshToken string } `json:"claudeAiOauth"`
	}
	if json.Unmarshal(kept, &now) != nil || now.SignIn.AccessToken != "new" || now.SignIn.RefreshToken != "newer" {
		t.Errorf("the sign-in is %+v", now)
	}
}

// aConsoleSignInThatRunsOut does it with a made-up profile of a Console account, as Claude's prompt
// for one leaves it. A worker finds it, although "claude auth login" left nothing.
func aConsoleSignInThatRunsOut(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize) {
	// Or it tries for some minutes before it says that it cannot renew.
	soon := strings.Replace(anthropic, "NODE_EXTRA_CA_CERTS=", "CLAUDE_CODE_MAX_RETRIES=1 NODE_EXTRA_CA_CERTS=", 1)
	soon = strings.Replace(soon, `exec %s "$@"`, `exec %s --debug-to-stderr "$@" 2>>$([ -w /sign-in/claude ] && echo /sign-in/claude/debug.log || echo /tmp/debug.log)`, 1)
	kept := renewed(ctx, t, answered{sandboxes, soon}, size, "credentials/default.json", map[string]string{
		"configs/default.json":     `{"version":"1.0","organization_id":"00000000-0000-0000-0000-000000000000","authentication":{"type":"user_oauth","client_id":"made-up"}}`,
		"credentials/default.json": `{"version":"1.0","type":"oauth_token","access_token":"old","refresh_token":"old","expires_at":1}`,
	})
	var now struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	if json.Unmarshal(kept, &now) != nil || now.Access != "new" || now.Refresh != "newer" {
		t.Errorf("the sign-in is %+v", now)
	}
}

// renewed puts signIn, the files of one that ran out, where all sandboxes find it, has a chat meet
// it, and returns what the file holds then has.
func renewed(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize, holds string, signIn map[string]string) []byte {
	t.Helper()
	dir := t.TempDir()
	project := lanes.Project{Name: "Harbor", Code: filepath.Join(dir, "Harbor")}
	rooms := roomsIn(dir, sandboxes, size, nil)
	booths, agent, chat := lanefiles.Booths{Rooms: rooms}, lanefiles.Claude{Sandboxes: sandboxes, SignIns: rooms.SignIns}, project.ChatSandbox()
	t.Cleanup(func() {
		if err := rooms.Remove(context.Background(), chat); err != nil {
			t.Error(err)
		}
	})
	claude := filepath.Join(rooms.SignIns.Dir, "claude")
	for name, content := range signIn {
		file := filepath.Join(claude, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := booths.Open(ctx, project); err != nil {
		t.Fatal(err)
	}

	talking, over := context.WithTimeout(ctx, machine.Patience)
	defer over()
	began, told, said := time.Now(), false, ""
	err := agent.Converse(talking, chat, lanes.Conversation{Brief: lanes.ChatBrief, Talk: lanes.Talk{
		Listen: func() (string, bool) {
			if !told {
				told = true
				return "Good morning.", true
			}
			<-talking.Done()
			return "", false
		},
		Heard: func(heard lanes.Heard) {
			if heard.Step.Text != "" {
				said += heard.Step.Text + "\n"
			}
			if heard.Ended {
				over()
			}
		},
	}})
	if !strings.HasSuffix(said, "it is renewed\nGood morning.\n") {
		var seen bytes.Buffer
		_ = sandboxes.Run(ctx, chat, shared.SandboxCommand{Args: []string{"sh", "-c", "ls -lnR /sign-in/claude; cat /sign-in/claude/credentials/default.json; echo; echo ---renewal; grep -i 'wif\\|oauth\\|profile\\|credential\\|ERROR' /sign-in/claude/debug.log | tail -40; echo ---chat; grep -i 'wif\\|oauth\\|profile\\|credential\\|ERROR' /tmp/debug.log | tail -40; echo ---asked; cat /tmp/asked"}, Out: &seen})
		t.Log(seen.String())
		t.Fatalf("it ended with %v and said %q", err, said)
	}
	t.Logf("an answer with a sign-in that ran out took %.1f s", time.Since(began).Seconds())
	var asked bytes.Buffer
	if err := sandboxes.Run(ctx, chat, shared.SandboxCommand{Args: []string{"cat", "/tmp/asked"}, Out: &asked}); err != nil || strings.Contains(asked.String(), "oauth") {
		t.Errorf("a sandbox that cannot write the sign-in used up what renews it: %v\n%s", err, &asked)
	}
	data, err := os.ReadFile(filepath.Join(claude, filepath.FromSlash(holds)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
