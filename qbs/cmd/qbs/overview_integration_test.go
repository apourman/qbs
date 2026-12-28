package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	overviewcli "github.com/apourman/qbs/qbs/overview/presentation"
)

// projects writes files, by path, into a new folder of projects.
func projects(t *testing.T, files map[string]string) string {
	t.Helper()
	folder := t.TempDir()
	for name, content := range files {
		path := filepath.Join(folder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

func request(h http.Handler, method, url, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("content-type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

func TestOverviewShowsEveryProject(t *testing.T) {
	folder := projects(t, map[string]string{
		"one/.git/HEAD":                         "",
		"one/.backlog/items/001-a.md":           "---\ntitle: \"First: one\"\nstatus: done\ncreated: 2026-12-01\n---\n\nText",
		"one/.backlog/items/002-b.md":           "---\ntitle: Ready\nstatus: open\nblocked-by: 001\ncreated: 2026-12-02\n---\n",
		"one/.backlog/items/003-c.md":           "---\ntitle: Stuck\nstatus: triage\nblocked-by: 002\ncreated: 2026-12-03\n---\n",
		"one/.specs/auth/spec.md":               "# Sign in\n\nThe horse gate.",
		"one/.artifacts/ui/node_modules/x/r.md": "# Not a note",
		"one/research/code.md":                  "# Source code, not notes",
		"two/.git":                              "gitdir: elsewhere",
		"two/.backlog/items/001-a.md":           "---\ntitle: Other\nstatus: open\nblocked-by: 002\ncreated: 2026-12-04\n---\n",
		"plain/readme.md":                       "",
		"stored/two/specs/x/spec.md":            "",
		"vaulted/research/topic/find.md":        "# Found out",
	})
	if err := os.Symlink(filepath.Join(folder, "stored", "two", "specs"), filepath.Join(folder, "two", ".specs")); err != nil {
		t.Skip("no symbolic links here: ", err)
	}
	h := overviewcli.Handler(commands().Overview.Open(folder))
	rec := request(h, "GET", "http://localhost/api/overview", "")
	var got struct {
		Projects []struct {
			Name  string
			Board bool
		}
		Items []struct{ Project, ID, Status, WaitsOn string }
		Notes []struct{ Project, Path, Title string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %v: %s", rec.Code, err, rec.Body)
	}
	var lines []string
	for _, p := range got.Projects {
		line := p.Name
		if p.Board {
			line += " board"
		}
		lines = append(lines, line)
	}
	for _, i := range got.Items {
		lines = append(lines, strings.TrimSpace(i.Project+" "+i.ID+" "+i.Status+" "+i.WaitsOn))
	}
	notes := map[string]bool{}
	for _, n := range got.Notes {
		notes[n.Project+" "+n.Path+" "+n.Title] = true
	}
	want := "one board, two board, vaulted, two 001-a open 002, one 003-c triage 002, one 002-b open, one 001-a done"
	if s := strings.Join(lines, ", "); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
	for _, note := range []string{"one specs/auth/spec.md Sign in", "two specs/x/spec.md x spec", "vaulted research/topic/find.md Found out"} {
		if !notes[note] {
			t.Errorf("missing %q in %v", note, notes)
		}
	}
	if len(notes) != 3 {
		t.Errorf("notes = %v", notes)
	}

	if body := request(h, "GET", "http://localhost/api/search?q=HORSE+one", "").Body.String(); !strings.Contains(body, "specs/auth/spec.md") || !strings.Contains(body, `"items":[]`) {
		t.Errorf("search = %s", body)
	}
	if body := request(h, "GET", "http://localhost/api/items/one/001-a", "").Body.String(); !strings.Contains(body, `"text":"Text"`) || !strings.Contains(body, `"title":"First: one"`) {
		t.Errorf("item = %s", body)
	}
}

func TestOverviewEditsOnlyTheProjectsOwnBoard(t *testing.T) {
	const item = "---\ntitle: Same\nkind: \narea: \nstatus: open\nsource: \ncreated: 2026-12-01\n---\n\n\n"
	folder := projects(t, map[string]string{"one/.backlog/items/001-a.md": item, "my app/.backlog/items/001-a.md": item, "notes/.specs/x/spec.md": ""})
	h := overviewcli.Handler(commands().Overview.Open(folder))
	if page := request(h, "GET", "http://localhost/p/my%20app/items/001-a", ""); !strings.Contains(page.Body.String(), `<base href="/p/my%20app/">`) || !strings.Contains(page.Body.String(), `href="/?project=my+app"`) {
		t.Errorf("the board does not know where it is: %d %.300s", page.Code, page.Body)
	}
	if rec := request(h, "PUT", "http://localhost/p/my%20app/api/items/001-a", `{"status":"done"}`); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	for project, want := range map[string]string{"one": "status: open", "my app": "status: done"} {
		if data, _ := os.ReadFile(filepath.Join(folder, project, ".backlog", "items", "001-a.md")); !strings.Contains(string(data), want) {
			t.Errorf("%s: want %q in\n%s", project, want, data)
		}
	}
	for _, path := range []string{"/p/nothing/", "/p/notes/"} {
		if rec := request(h, "GET", "http://localhost"+path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
}

// A project from someone else can hold links, which Git keeps like any file.
func TestOverviewFollowsNoLinkThatAProjectBrings(t *testing.T) {
	folder := projects(t, map[string]string{
		"private.md":                       "# Private",
		"repos/evil/.git/HEAD":             "",
		"repos/evil/page.html":             "<title>Look at me</title>",
		"repos/evil/.backlog/items/001.md": "---\ntitle: Ordinary\nstatus: open\n---\n",
		"repos/plain/page.html":            "<title>Look at me</title>",
		"repos/plain/specs/x/spec.md":      "# Ordinary",
		"repos/whole/.git/HEAD":            "",
	})
	if err := os.Mkdir(filepath.Join(folder, "repos/whole/.backlog"), 0o755); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{
		"evil/.backlog/items/002.md": "../../../../private.md",
		"evil/.artifacts":            "../..",
		"evil/.research":             "..",
		"evil/.specs":                ".",
		"plain/artifacts":            "..",
		"whole/.backlog/items":       "../../..",
	} {
		if err := os.Symlink(to, filepath.Join(folder, "repos", link)); err != nil {
			t.Skip("no symbolic links here: ", err)
		}
	}
	h := overviewcli.Handler(commands().Overview.Open(filepath.Join(folder, "repos")))
	got := request(h, "GET", "http://localhost/api/overview", "").Body.String()
	if !strings.Contains(got, "Ordinary") || !strings.Contains(got, "specs/x/spec.md") {
		t.Errorf("what is ordinary does not show: %.600s", got)
	}
	for _, linked := range []string{"Private", "Look at me", `"002"`, `"private"`} {
		if strings.Contains(got, linked) {
			t.Errorf("%s shows: %.600s", linked, got)
		}
	}
	for _, path := range []string{
		"/files/evil/artifacts/private.md", "/files/evil/artifacts/repos/evil/page.html", "/files/evil/specs/page.html",
		"/files/plain/artifacts/plain/page.html", "/api/items/evil/002", "/api/items/whole/private",
	} {
		if rec := request(h, "GET", "http://localhost"+path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d %.200s, want 404", path, rec.Code, rec.Body)
		}
	}
	if rec := request(h, "PUT", "http://localhost/p/evil/api/items/002", `{"status":"done"}`); rec.Code != http.StatusNotFound {
		t.Errorf("PUT = %d %s, want 404", rec.Code, rec.Body)
	}
	// The board, and so qbs backlog, takes a linked items folder for no folder of items.
	for method, path := range map[string]string{"PUT": "/p/whole/api/items/private", "POST": "/p/whole/api/items"} {
		if rec := request(h, method, "http://localhost"+path, `{"title":"new","status":"done"}`); rec.Code < 400 {
			t.Errorf("%s %s = %d %s, want a refusal", method, path, rec.Code, rec.Body)
		}
	}
	if added, _ := filepath.Glob(filepath.Join(folder, "[0-9]*.md")); len(added) > 0 {
		t.Errorf("items were written outside the project: %v", added)
	}
	if data, _ := os.ReadFile(filepath.Join(folder, "private.md")); string(data) != "# Private" {
		t.Errorf("a file outside the project was changed: %s", data)
	}
}

func TestTheBoardShowsNoFileFromOutsideTheProject(t *testing.T) {
	const item = "---\ntitle: Ordinary\nstatus: open\n---\n"
	folder := projects(t, map[string]string{
		"private/spec.md":                   "private",
		"private/assets/1.txt":              "private",
		"vault/.backlog/items/001.md":       item,
		"vault/.backlog/items/assets/1.txt": "own",
		"vault/.specs/x/spec.md":            "own",
		"repos/evil/.backlog/items/001.md":  item,
		"repos/evil/.specs/own/spec.md":     "own",
		"repos/evil/.specs/file/notes.md":   "",
		"repos/whole/.backlog/notes.md":     "",
		"repos/linked/notes.md":             "",
	})
	for link, to := range map[string]string{
		"evil/.backlog/items/assets": "../../../../private",
		"evil/.specs/file/spec.md":   "../../../../private/spec.md",
		"evil/.specs/area":           "../../../private",
		"whole/.backlog/items":       "../../../private",
		"linked/.backlog":            filepath.Join(folder, "vault", ".backlog"),
		"linked/.specs":              filepath.Join(folder, "vault", ".specs"),
	} {
		if err := os.Symlink(to, filepath.Join(folder, "repos", link)); err != nil {
			t.Skip("no symbolic links here: ", err)
		}
	}
	h := overviewcli.Handler(commands().Overview.Open(filepath.Join(folder, "repos")))
	for path, want := range map[string]int{
		"/p/evil/assets/spec.md": 404, "/p/evil/specs/file/spec.md": 404, "/p/evil/specs/area/spec.md": 404, "/p/whole/assets/1.txt": 404,
		"/p/evil/specs/own/spec.md": 200, "/p/linked/assets/1.txt": 200, "/p/linked/specs/x/spec.md": 200,
	} {
		if rec := request(h, "GET", "http://localhost"+path, ""); rec.Code != want || want == 200 && rec.Body.String() != "own" {
			t.Errorf("GET %s = %d %.200s, want %d", path, rec.Code, rec.Body, want)
		}
	}
	if got := strings.TrimSpace(request(h, "GET", "http://localhost/p/evil/api/specs", "").Body.String()); got != `["own"]` {
		t.Errorf("the board links to the specs of %s, want only its own", got)
	}
}

func TestAnItemTooLargeToReadIsNamedOnBothPages(t *testing.T) {
	folder := projects(t, map[string]string{
		"one/.backlog/items/001-a.md":     "---\ntitle: Ordinary\nstatus: open\n---\n\nText",
		"one/.backlog/items/002-large.md": strings.Repeat("a", 5<<20),
	})
	h := overviewcli.Handler(commands().Overview.Open(folder))
	for _, path := range []string{"/api/overview", "/p/one/api/items"} {
		if got := request(h, "GET", "http://localhost"+path, "").Body.String(); !strings.Contains(got, "Ordinary") || !strings.Contains(got, "002-large.md is larger than 4 MB") {
			t.Errorf("GET %s = %.600s, want the ordinary item and the name of the large one", path, got)
		}
	}
	if rec := request(h, "GET", "http://localhost/api/items/one/001-a", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"text":"Text"`) {
		t.Errorf("the item beside it does not open: %d %.300s", rec.Code, rec.Body)
	}
	if rec := request(h, "GET", "http://localhost/api/items/one/002-large", ""); !strings.Contains(rec.Body.String(), "larger than 4 MB") {
		t.Errorf("the large one does not say why it is left out: %d %.300s", rec.Code, rec.Body)
	}
}

func TestOverviewKeepsNotesPrivate(t *testing.T) {
	folder := projects(t, map[string]string{
		"one/.artifacts/ui/mock.html":          "<title>Mock</title><script>1</script>",
		"one/.specs/x/spec.md":                 "# X",
		"one/secret.md":                        "# Secret",
		"one/.backlog/items/assets/001-1.html": "<script>1</script>",
	})
	if err := os.Symlink(filepath.Join(folder, "one", "secret.md"), filepath.Join(folder, "one", ".specs", "x", "link.md")); err != nil {
		t.Skip("no symbolic links here: ", err)
	}
	h := overviewcli.Handler(commands().Overview.Open(folder))
	for _, path := range []string{"/files/one/artifacts/ui/mock.html", "/p/one/assets/001-1.html"} {
		page := request(h, "GET", "http://localhost"+path, "")
		if policy := page.Header().Get("Content-Security-Policy"); page.Code != http.StatusOK || !strings.HasPrefix(policy, "sandbox ") || strings.Contains(policy, "allow-same-origin") {
			t.Errorf("%s is not sandboxed: %d %q", path, page.Code, policy)
		}
	}
	for _, path := range []string{
		"/files/one/specs/x/link.md", "/api/notes/one/specs/x/link.md", "/files/one/specs/..%2F..%2Fsecret.md", "/api/notes/one/specs/..%2F..%2Fsecret.md",
		"/files/one/secret.md", "/files/..%2Fone/specs/x/spec.md", "/files/one/specs/x", "/files/one/specs/", "/files/one/git/config",
	} {
		if rec := request(h, "GET", "http://localhost"+path, ""); rec.Code < 400 || strings.Contains(rec.Body.String(), "Secret") {
			t.Errorf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
	}
	for _, path := range []string{"/", "/api/overview", "/files/one/specs/x/spec.md", "/p/one/"} {
		if rec := request(h, "GET", "http://evil.example"+path, ""); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s from another host = %d, want 403", path, rec.Code)
		}
	}
	// The escaping link is reported, and everything else still shows.
	body := request(h, "GET", "http://localhost/api/overview", "").Body.String()
	if !strings.Contains(body, `"title":"X"`) || !strings.Contains(body, "link.md") || strings.Contains(body, "Secret") {
		t.Errorf("overview = %s", body)
	}
}

func TestOverviewSaysWhereTheCodeIsWithoutItsAddress(t *testing.T) {
	home, err := filepath.EvalSymlinks(projects(t, map[string]string{
		"repos/copied/README.md": "# Copied\n\nWhat it [does](x.md).\n", "vault/copied/specs/x/spec.md": "",
		"repos/here/.specs/x/spec.md": "", "repos/plain/.specs/x/spec.md": "",
	}))
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(home, "repos")
	if err := os.Symlink(filepath.Join(home, "vault", "copied", "specs"), filepath.Join(folder, "copied", ".specs")); err != nil {
		t.Skip("no symbolic links here: ", err)
	}
	memory := filepath.Join(home, ".claude", "projects", regexp.MustCompile(`[/\\:._]`).ReplaceAllString(filepath.Join(folder, "here"), "-"), "memory")
	if err := os.MkdirAll(memory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(memory, "likes-blue.md"), []byte("---\nname: likes-blue\ndescription: Likes blue\n---\n\nWhy."), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"copied", "here"} {
		runGit(t, filepath.Join(folder, name), "init", "-q")
	}
	runGit(t, filepath.Join(folder, "copied"), "remote", "add", "origin", "https://me:hunter2@example.com/x.git")
	t.Setenv("HOME", home)
	note := filepath.Join(home, "vault", "Saving status.md")
	if err := os.MkdirAll(filepath.Dir(note), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note, []byte("# Saving status\n\n**Needs attention.** The disk is full.\n\n- Last\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := request(overviewcli.Handler(commands().Overview.Open(folder)), "GET", "http://localhost/api/overview", "").Body.String()
	for _, want := range []string{
		`{"name":"copied","board":false,"about":"What it does.","copyHost":"example.com","onlyHere":false,"dir":"~/repos/copied","notesDir":"~/vault/copied","places":[{"host":"example.com","name":"x","url":"https://example.com/x"}]}`,
		`{"name":"here","board":false,"about":"","copyHost":"","onlyHere":true,"dir":"~/repos/here","notesDir":"~/repos/here","places":[]}`,
		`{"name":"plain","board":false,"about":"","copyHost":"","onlyHere":false,"dir":"~/repos/plain","notesDir":"~/repos/plain","places":[]}`,
		`"path":"memory/likes-blue.md","title":"Likes blue","kind":"memory"`,
		`"problem":"The disk is full."`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in\n%s", want, body)
		}
	}
	if strings.Contains(body, "hunter2") {
		t.Error("a remote's password was sent to the page")
	}
}
