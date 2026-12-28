package presentation_test

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAnswersStayTheSame holds each answer the page reads to the byte.
func TestAnswersStayTheSame(t *testing.T) {
	root := t.TempDir()
	h, dir := serve(t, root)
	for path, text := range map[string]string{
		".backlog/items/001-first.md":     "---\ntitle: First\nstatus: open\nticket: #12\n---\n\nText <b>.\n",
		".backlog/items/002-second.md":    "---\ntitle: \"Second: it\"\nstatus: open\nblocked-by: 001\n---\n",
		".backlog/items/003-bare.md":      "No frontmatter",
		".backlog/items/assets/1.txt":     "picture",
		".backlog/items/assets/in/2.html": "<p>",
		".specs/chat/spec.md":             "# Chat",
		".specs/notes/other.md":           "no spec",
	} {
		file := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A file for an item too large to read.
	large := filepath.Join(dir, "004-large.md")
	if err := os.WriteFile(large, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(large, 5<<20); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ method, path, body, want string }{
		{"GET", "/api/items", "", `200 OK | application/json |  |  | {"items":[{"body":"Text \u003cb\u003e.","id":"001-first","status":"open","ticket":"#12","title":"First","version":"54f762a5d7638504"},{"blocked-by":"001","body":"","id":"002-second","status":"open","title":"\"Second: it\"","version":"78a09df3d37f83cb","waits-on":"001"},{"body":"No frontmatter","id":"003-bare","version":"97e06a9d96c3d52f"}],"problem":"004-large.md is larger than 4 MB, so it is left out"}`},
		{"GET", "/api/specs", "", `200 OK | application/json |  |  | ["chat"]`},
		{"POST", "/api/items", `{"title":"Third","created":"2026-12-01","ticket":"#13","waits-on":"9","id":"no","body":" B "}`, `201 Created | application/json |  |  | {"body":" B ","created":"2026-12-01","id":"005-third","status":"open","ticket":"#13","title":"Third","version":"0de115272d478d27","waits-on":"9"}`},
		{"POST", "/api/items", `{"title":" "}`, `400 Bad Request | application/json |  |  | {"error":"title required"}`},
		{"POST", "/api/items", `null`, `400 Bad Request | application/json |  |  | {"error":"title required"}`},
		{"POST", "/api/items", `{"title":1}`, `400 Bad Request | application/json |  |  | {"error":"json: cannot unmarshal number into Go value of type string"}`},
		{"PUT", "/api/items/001-first", `{"status":"done","ticket":"","plan":"b","id":"002-second"}`, `200 OK | application/json |  |  | {"body":"Text \u003cb\u003e.","id":"001-first","plan":"b","status":"done","ticket":"","title":"First","version":"a1f1578d229f7cba"}`},
		{"PUT", "/api/items/001-first", `{"status":"open","version":"old"}`, `409 Conflict | application/json |  |  | {"error":"this item changed since you opened it; copy your edits, reload, and save again"}`},
		{"PUT", "/api/items/001-first", `{`, `400 Bad Request | application/json |  |  | {"error":"unexpected EOF"}`},
		{"PUT", "/api/items/001-first", `null`, `200 OK | application/json |  |  | {"area":"","body":"Text \u003cb\u003e.","created":"","id":"001-first","kind":"","plan":"b","source":"","status":"done","title":"First","version":"a1f1578d229f7cba"}`},
		{"PUT", "/api/items/009-none", `{"version":"old"}`, `404 Not Found | application/json |  |  | {"error":"not found"}`},
		{"PUT", "/api/items/..%2Fitems%2F001-first", `{}`, `404 Not Found | application/json |  |  | {"error":"not found"}`},
		{"PUT", "/api/items/004-large", `{}`, `500 Internal Server Error | application/json |  |  | {"error":"004-large.md is larger than 4 MB, so it is left out"}`},
		{"GET", "/assets/1.txt", "", `200 OK | text/plain; charset=utf-8 | sandbox |  | picture`},
		{"GET", "/assets/in", "", `301 Moved Permanently |  | sandbox | in/ | `},
		{"GET", "/assets/in/2.html", "", `200 OK | text/html; charset=utf-8 | sandbox |  | <p>`},
		{"GET", "/assets/none.png", "", `404 Not Found | text/plain; charset=utf-8 | sandbox |  | 404 page not found`},
		{"GET", "/assets/..%2F001-first.md", "", `404 Not Found | text/plain; charset=utf-8 | sandbox |  | 404 page not found`},
		{"GET", "/specs/chat/spec.md", "", `200 OK | text/plain; charset=utf-8 | sandbox |  | # Chat`},
		{"GET", "/specs/%2Fchat/spec.md", "", `200 OK | text/plain; charset=utf-8 | sandbox |  | # Chat`},
		{"GET", "/specs/none/spec.md", "", `404 Not Found | text/plain; charset=utf-8 | sandbox |  | 404 page not found`},
		{"GET", "/specs/..%2F.specs%2Fchat/spec.md", "", `400 Bad Request | text/plain; charset=utf-8 | sandbox |  | invalid URL path`},
	} {
		req := httptest.NewRequest(c.method, "http://localhost"+c.path, strings.NewReader(c.body))
		req.Header.Set("content-type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		sandbox, _, _ := strings.Cut(rec.Header().Get("Content-Security-Policy"), " ")
		got := strings.Join([]string{rec.Result().Status, rec.Header().Get("Content-Type"), sandbox, rec.Header().Get("Location"), strings.TrimSpace(rec.Body.String())}, " | ")
		if got != c.want {
			t.Errorf("%s %s %s\ngot  %s\nwant %s", c.method, c.path, c.body, got, c.want)
		}
	}
	for name, want := range map[string]string{
		"001-first.md": "---\ntitle: First\nkind: \narea: \nstatus: done\nsource: \ncreated: \nplan: b\n---\n\nText <b>.\n",
		"005-third.md": "---\ntitle: Third\nkind: \narea: \nstatus: open\nsource: \ncreated: 2026-12-01\nticket: #13\n---\n\nB\n",
	} {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v, want %q", name, got, err, want)
		}
	}
}
