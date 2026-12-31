package tests

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// openai stands in for OpenAI's servers inside a sandbox, for Codex's own command there. It takes
// only the sign-in called new, hands that out for what renews the one called old and to whoever
// brings the code made-up, and keeps what it was asked in /tmp/asked. Its model runs one command in a
// conversation with the word lift, and otherwise says good morning. In /tmp/saw is what it was told.
const openai = `cat >/tmp/openai.py <<'END'
import base64, http.server, json, ssl, time
part = lambda what: base64.urlsafe_b64encode(json.dumps(what).encode()).decode().rstrip("=")
token = lambda name: ".".join([part({"alg": "none"}), part({"exp": int(time.time()) + 864000, "name": name, "email": "somebody@example.com",
    "https://api.openai.com/auth": {"chatgpt_plan_type": "plus", "chatgpt_account_id": "made-up", "chatgpt_user_id": "somebody"}}), "x"])
class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def answer(self, code, body, kind="application/json"):
        body = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(code); self.send_header("content-type", kind); self.send_header("content-length", str(len(body))); self.end_headers()
        self.wfile.write(body)
    def do_GET(self):
        path = self.path.split("?")[0]
        if path.endswith("/accounts/check"): return self.answer(200, {"accounts": [{"id": "made-up", "workspace_backend_origin": "https://chatgpt.com", "account_routing_override": "NO_CONSTRAINT"}]})
        self.answer(426 if path.endswith("/responses") else 404, {})
    do_HEAD = do_GET
    def do_POST(self):
        asked = self.rfile.read(int(self.headers.get("content-length") or 0)).decode(errors="replace")
        path = self.path.split("?")[0]
        with open("/tmp/asked", "a") as file: file.write(path + "\n")
        if path == "/oauth/token":
            if "renews-old" not in asked and "code=made-up" not in asked: return self.answer(400, {"error": {"code": "refresh_token_reused", "message": "used"}})
            return self.answer(200, {"id_token": token("id"), "access_token": token("new"), "refresh_token": "renews-new", "expires_in": 864000})
        if not path.endswith("/responses"): return self.answer(404, {})
        name = json.loads(base64.urlsafe_b64decode(self.headers["authorization"].split(".")[1] + "=="))["name"]
        if name != "new": return self.answer(401, {"error": {"message": "Your token has expired.", "code": "token_expired"}})
        with open("/tmp/saw", "a") as file: file.write(asked + "\n")
        said = json.loads(asked)["input"]
        ran = any(item.get("type", "").endswith("call_output") for item in said)
        events = [{"type": "response.created", "response": {"id": "r1"}}]
        if "lift" in asked and not ran:
            events.append({"type": "response.output_item.done", "item": {"type": "function_call", "call_id": "c1", "name": "exec_command", "arguments": json.dumps({"cmd": "sleep 2; echo crane >crane.txt"})}})
        else:
            events.append({"type": "response.output_item.done", "item": {"type": "message", "role": "assistant", "id": "m1", "content": [{"type": "output_text", "text": "Good morning."}]}})
        events.append({"type": "response.completed", "response": {"id": "r1", "usage": {"input_tokens": 100, "input_tokens_details": {"cached_tokens": 40}, "output_tokens": 7, "output_tokens_details": {"reasoning_tokens": 2}, "total_tokens": 107}}})
        self.answer(200, "".join("event: %s\ndata: %s\n\n" % (event["type"], json.dumps(event)) for event in events).encode(), "text/event-stream")
server = http.server.ThreadingHTTPServer(("127.0.0.1", 443), Handler)
context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain("/tmp/made-up.pem", "/tmp/made-up.key")
server.socket = context.wrap_socket(server.socket, server_side=True)
server.serve_forever()
END
set -e
cd /tmp
touch asked saw
openssl req -x509 -newkey rsa:2048 -nodes -keyout ca.key -out ca.pem -days 2 -subj /CN=made-up-ca 2>/dev/null
openssl req -newkey rsa:2048 -nodes -keyout made-up.key -out made-up.csr -subj /CN=made-up 2>/dev/null
printf 'subjectAltName=DNS:chatgpt.com,DNS:auth.openai.com,DNS:api.openai.com\nbasicConstraints=CA:FALSE\n' >ext
openssl x509 -req -in made-up.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days 2 -extfile ext -out made-up.pem 2>/dev/null
echo 127.0.0.1 chatgpt.com auth.openai.com api.openai.com ab.chatgpt.com >>/etc/hosts
codex=$(readlink -f "$(command -v codex)")
rm -f /usr/local/bin/codex
printf '#!/bin/sh\nexport CODEX_CA_CERTIFICATE=/tmp/ca.pem\n[ "$1" != app-server ] || set -- "$@" -c features.enable_request_compression=false\nexec %s "$@"\n' "$codex" >/usr/local/bin/codex
chmod 755 /usr/local/bin/codex
nohup python3 openai.py >openai.log 2>&1 &
for i in $(seq 600); do curl -s --cacert ca.pem https://chatgpt.com/ >/dev/null && exit; sleep 0.1; done
cat openai.log; exit 1`

// aSignInToCodexByLink signs in as somebody on qbs's page does, with a made-up answer of OpenAI. That
// Codex opens the BROWSER it is told of, and waits at port 1455, is in none of its guides.
func aSignInToCodexByLink(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize) {
	dir := t.TempDir()
	sandboxes = answered{sandboxes, openai}
	rooms, kept := roomsIn(dir, sandboxes, size, nil), &lanefiles.Folder{Dir: filepath.Join(dir, "lanes")}
	agent := lanefiles.Codex{Sandboxes: sandboxes, SignIns: rooms.SignIns}
	began, answer := time.Now(), make(chan string, 1)
	signedIn, err := workers.NewSignInToAgentUseCase(kept, rooms, agent).Execute(ctx, workers.SignInToAgentInput{ShowLink: func(link string) {
		go func() {
			said := approve(ctx, link)
			if _, page, sent := strings.Cut(said, " "); sent { // Codex waits until the browser has its last page
				if resp, err := http.Get(page); err == nil {
					resp.Body.Close()
				}
			}
			answer <- said
		}()
	}})
	said := ""
	select {
	case said = <-answer:
	case <-time.After(machine.Patience): // no link came
	}
	if !signedIn || err != nil || !strings.HasPrefix(said, "302 http://127.0.0.1:1455/success") {
		t.Fatalf("signed in: %v, %v, and the browser got %q", signedIn, err, said)
	}
	t.Logf("signing in took %.1f s", time.Since(began).Seconds())
	if data, err := os.ReadFile(filepath.Join(rooms.SignIns.Dir, "codex", "auth.json")); err != nil || !strings.Contains(string(data), "renews-new") {
		t.Errorf("the sign-in was not kept: %v", err)
	}
	if there, err := rooms.Kept(ctx); err != nil || there["qbs-sign-in-codex"] {
		t.Errorf("the sandbox goes on: %v, %v", there, err)
	}
}

// codexInARealSandbox has Codex's own command work with a made-up sign-in that ran out. That it would
// use up what renews that one without the address it is told, that it finds what the kit has, and
// that it carries on a conversation of which only one folder is left, is in none of its guides.
func codexInARealSandbox(ctx context.Context, t *testing.T, sandboxes shared.Sandboxes, size shared.SandboxSize) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := lanes.Project{Name: "Harbor", Code: filepath.Join(home, "Harbor")}
	sandboxes = answered{sandboxes, openai}
	rooms, name := roomsIn(home, sandboxes, size, nil), project.SandboxOf("Codex", 1)
	agent := lanefiles.Codex{Sandboxes: sandboxes, SignIns: rooms.SignIns}
	part := func(what map[string]any) string {
		data, _ := json.Marshal(what)
		return base64.RawURLEncoding.EncodeToString(data)
	}
	token := part(map[string]any{"alg": "none"}) + "." + part(map[string]any{"exp": time.Now().Add(-time.Minute).Unix(), "name": "old", "https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": "plus", "chatgpt_account_id": "made-up"}}) + ".x"
	signIn := filepath.Join(rooms.SignIns.Dir, "codex", "auth.json")
	if err := os.MkdirAll(filepath.Dir(signIn), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(signIn, fmt.Appendf(nil, `{"auth_mode": "chatgpt", "OPENAI_API_KEY": null, "tokens": {"id_token": %q, "access_token": %q, "refresh_token": "renews-old", "account_id": "made-up"}, "last_refresh": %q}`, token, token, time.Now().UTC().Format(time.RFC3339)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rooms.Remove(context.Background(), name); err != nil {
			t.Error(err)
		}
	})
	if _, err := rooms.Open(ctx, project, agent.Name(), name); err != nil {
		t.Fatal(err)
	}
	in := func(script string) string {
		var said bytes.Buffer
		if err := sandboxes.Run(ctx, name, shared.SandboxCommand{Args: []string{"sh", "-c", script}, Out: &said, Err: &said}); err != nil {
			t.Errorf("%s: %v: %s", script, err, &said)
		}
		return said.String()
	}
	in("mkdir -p project && git -C project init -q")
	if signedIn, err := agent.SignedIn(ctx, name); !signedIn || err != nil {
		t.Fatalf("signed in: %v, %v", signedIn, err)
	}

	session, used, took := "", lanes.Spent{}, 0
	// tell has it hear more, if there is any, as soon as it runs something.
	tell := func(message, more string) (steps string) {
		t.Helper()
		working, over := context.WithTimeout(ctx, machine.Patience)
		defer over()
		ended, runs, told := make(chan struct{}), make(chan struct{}, 1), 0
		if err := agent.Work(working, name, lanes.Talk{Session: session, Model: "gpt-6.2-sol", Listen: func() (string, bool) {
			told++
			if told == 1 {
				return message, true
			}
			if told == 2 && more != "" {
				select {
				case <-runs:
				case <-working.Done():
				}
				return more, true
			}
			select {
			case <-ended:
			case <-working.Done():
			}
			return "", false
		}, Heard: func(heard lanes.Heard) {
			if heard.Session != "" {
				session = heard.Session
			}
			if heard.Took {
				took++
			}
			if heard.Measure != nil {
				used = used.Add(heard.Measure.Used)
			}
			steps += heard.Step.Text + "\n"
			if strings.HasPrefix(heard.Step.Text, "Ran ") {
				runs <- struct{}{}
			}
			if heard.Ended {
				close(ended)
			}
		}}); err != nil {
			t.Fatalf("it ended with %v after %q", err, steps)
		}
		return strings.Join(strings.Fields(steps), " ")
	}
	began := time.Now()
	if steps := tell("Make it lift.", "Paint it blue."); steps != "The sign-in to Codex ran out, so it is renewed Ran sleep 2; echo crane >crane.txt Good morning." {
		t.Fatalf("it did %q", steps)
	}
	t.Logf("work with a sign-in that ran out took %.1f s", time.Since(began).Seconds())
	asked := in("cat /tmp/asked; cat project/crane.txt")
	if strings.Contains(asked, "oauth") || !strings.HasSuffix(asked, "crane\n") {
		t.Errorf("a sandbox that cannot write the sign-in used up what renews it, or made nothing:\n%s", asked)
	}
	if strings.Contains(asked, "/ps/") { // where Codex finds what the user connected to ChatGPT
		t.Errorf("it asked for what the user connected:\n%s", asked)
	}
	if data, err := os.ReadFile(signIn); err != nil || !strings.Contains(string(data), "renews-new") {
		t.Errorf("the sign-in is not the new one: %v", err)
	}
	if made := (lanes.Tokens{In: 120, Out: 14, CacheRead: 80}); used["gpt-6.2-sol"] != made || took != 2 {
		t.Errorf("it used %+v and took %d messages", used, took)
	}
	saw := in("cat /tmp/saw")
	for _, part := range []string{"# In a worker's sandbox", "Make it lift.", "Paint it blue.", "ponytail", "explorer"} {
		if !strings.Contains(saw, part) {
			t.Errorf("its model was not told %q", part)
		}
	}

	in("sudo truncate -s 0 /tmp/saw")
	if steps := tell("Thank you.", ""); steps != "Good morning." {
		t.Errorf("carrying on it did %q", steps)
	}
	if saw := in("cat /tmp/saw"); !strings.Contains(saw, "Make it lift.") || used["gpt-6.2-sol"].Out != 21 {
		t.Errorf("it carried on another conversation, or counted twice: %+v", used)
	}
	if made, err := sandboxes.List(ctx); err != nil || slices.ContainsFunc(made, func(s shared.MadeSandbox) bool { return s.Name == "qbs-renew-codex" }) {
		t.Errorf("there are %+v, %v", made, err)
	}
}
