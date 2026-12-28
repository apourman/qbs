package presentation_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	backlogfiles "github.com/apourman/qbs/qbs/backlog/data"
	backlog "github.com/apourman/qbs/qbs/backlog/domain"
	backlogweb "github.com/apourman/qbs/qbs/backlog/presentation"
	app "github.com/apourman/qbs/qbs/backlog/usecases"
)

// serve wires the handler to item files in root/.backlog/items and specs in
// root/.specs, as qbs backlog does, and returns it with the items directory.
func serve(t *testing.T, root string) (http.Handler, string) {
	t.Helper()
	dir := filepath.Join(root, ".backlog", "items")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return board(root).Handler(filepath.Base(root), "/", "/"), dir
}

// board is the board of the project at root.
func board(root string) backlogweb.Board {
	items, specs := backlogfiles.Store{Dir: filepath.Join(root, ".backlog", "items")}, backlogfiles.Specs{Dir: filepath.Join(root, ".specs")}
	return backlogweb.Board{
		ListItems:  app.NewListItemsUseCase(items),
		CreateItem: app.NewCreateItemUseCase(items),
		UpdateItem: app.NewUpdateItemUseCase(items),
		ListSpecs:  app.NewListSpecsUseCase(specs),
		GetSpec:    app.NewGetSpecUseCase(specs),
		GetAsset:   app.NewGetAssetUseCase(backlogfiles.Images{Dir: filepath.Join(root, ".backlog")}),
	}
}

func do(t *testing.T, h http.Handler, method, path, body string) (int, backlog.Item) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "http://localhost:4317"+path, strings.NewReader(body))
	req.Header.Set("content-type", "application/json")
	h.ServeHTTP(rec, req)
	var item backlog.Item
	_ = json.Unmarshal(rec.Body.Bytes(), &item)
	return rec.Code, item
}

func TestCreateAndUpdateKeepItemFilesCompatible(t *testing.T) {
	h, dir := serve(t, t.TempDir())
	existing := "---\ntitle: Old\nkind: bug\narea: chat\nstatus: open\nsource: play-test\ncreated: 2026-10-21\nticket: .specs/chat/tickets/01-links.md\n---\n\nNotes.\n"
	if err := os.WriteFile(filepath.Join(dir, "012-old.md"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	code, item := do(t, h, "POST", "/api/items", `{"title":"Chat fades: instantly!","kind":"polish","body":"Like retail."}`)
	if code != http.StatusCreated || item["id"] != "013-chat-fades-instantly" || item["status"] != "open" {
		t.Fatalf("POST = %d %v", code, item)
	}

	code, item = do(t, h, "PUT", "/api/items/012-old", `{"status":"done"}`)
	if code != http.StatusOK || item["status"] != "done" {
		t.Fatalf("PUT = %d %v", code, item)
	}
	data, err := os.ReadFile(filepath.Join(dir, "012-old.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(existing, "status: open", "status: done", 1); string(data) != want {
		t.Errorf("updated file =\n%s\nwant\n%s", data, want)
	}

	stale := item["version"]
	if code, _ := do(t, h, "PUT", "/api/items/012-old", `{"status":"open","version":"`+stale+`"}`); code != http.StatusOK {
		t.Fatalf("PUT with current version = %d", code)
	}
	if code, _ := do(t, h, "PUT", "/api/items/012-old", `{"status":"dropped","version":"`+stale+`"}`); code != http.StatusConflict {
		t.Errorf("PUT with stale version = %d, want 409", code)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "012-old.md")); string(data) != existing {
		t.Errorf("stale save changed the file:\n%s", data)
	}

	if code, _ := do(t, h, "PUT", "/api/items/999-missing", `{}`); code != http.StatusNotFound {
		t.Errorf("PUT missing = %d", code)
	}
	if code, _ := do(t, h, "POST", "/api/items", `{"title":" "}`); code != http.StatusBadRequest {
		t.Errorf("POST without title = %d", code)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost/api/items", nil))
	var all struct{ Items []backlog.Item }
	if err := json.Unmarshal(rec.Body.Bytes(), &all); err != nil || len(all.Items) != 2 {
		t.Fatalf("GET = %s (%v)", rec.Body, err)
	}
}

func TestServesPageAtViewRoutes(t *testing.T) {
	h, _ := serve(t, t.TempDir())
	for _, path := range []string{"/", "/new", "/new/", "/items/012-old", "/items/012-old/", "/items/012-old/edit", "/items/012-old/edit/", "/items/012-old?kind=bug"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost"+path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<base href="/">`) {
			t.Errorf("GET %s: want 200 and the page's <base> tag, got status %d", path, rec.Code)
		}
	}
}

func TestPageNamesTheProject(t *testing.T) {
	h := board(t.TempDir()).Handler("my<app>", "/", "/?project=my+app&x")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost/", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `<title>my&lt;app&gt; · Backlog</title>`) || !strings.Contains(body, `<a class="project" href="/?project=my+app&amp;x" title="The project's page">my&lt;app&gt;</a>`) {
		t.Errorf("want the escaped project name in the title, and in the header as a link, got %.3000s", body)
	}
}

func TestServesEmbeddedImages(t *testing.T) {
	h, dir := serve(t, t.TempDir())
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "012-1.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost/assets/012-1.png", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "png" {
		t.Fatalf("GET asset = %d %q", rec.Code, rec.Body.String())
	}
}

func TestListsAndServesAreaSpecs(t *testing.T) {
	root := t.TempDir()
	h, _ := serve(t, root)
	for _, p := range []string{filepath.Join(root, ".specs", "chat"), filepath.Join(root, ".specs", "notes")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".specs", "chat", "spec.md"), []byte("# Chat"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost/api/specs", nil))
	if got := strings.TrimSpace(rec.Body.String()); got != `["chat"]` {
		t.Errorf("GET /api/specs = %s", got)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost/specs/chat/spec.md", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "# Chat" {
		t.Errorf("GET spec = %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("a spec is served as %q, want plain text", got)
	}
}

func TestEmptyOptionalFieldsAreNotWritten(t *testing.T) {
	h, dir := serve(t, t.TempDir())
	code, item := do(t, h, "POST", "/api/items", `{"title":"A","blocked-by":""}`)
	if code != http.StatusCreated {
		t.Fatalf("POST = %d", code)
	}
	if code, _ := do(t, h, "PUT", "/api/items/"+item["id"], `{"blocked-by":"001, 002"}`); code != http.StatusOK {
		t.Fatalf("PUT = %d", code)
	}
	data, _ := os.ReadFile(filepath.Join(dir, item["id"]+".md"))
	if !strings.Contains(string(data), "\nblocked-by: 001, 002\n") {
		t.Errorf("file =\n%s", data)
	}
	do(t, h, "PUT", "/api/items/"+item["id"], `{"blocked-by":""}`)
	if data, _ := os.ReadFile(filepath.Join(dir, item["id"]+".md")); strings.Contains(string(data), "blocked-by") {
		t.Errorf("empty blocked-by written:\n%s", data)
	}
}

func TestServesOnlySpecFiles(t *testing.T) {
	root := t.TempDir()
	h, _ := serve(t, root)
	if err := os.MkdirAll(filepath.Join(root, ".specs", "chat"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".specs", "chat", "notes.md"), []byte("private"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "spec.md"), []byte("private"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/specs/chat/notes.md", "/specs/", "/specs/chat/", "/specs/%2E%2E/spec.md"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost"+path, nil))
		if rec.Code == http.StatusOK {
			t.Errorf("GET %s = 200 %q, want refused", path, rec.Body.String())
		}
	}
}

func TestRefusesRequestsOtherSitesCouldSend(t *testing.T) {
	h, _ := serve(t, t.TempDir())
	for _, tc := range []struct {
		name, method, url, contentType string
		want                           int
	}{
		{"rebound host reads", "GET", "http://evil.example:4317/api/items", "", http.StatusForbidden},
		{"rebound host writes", "POST", "http://evil.example:4317/api/items", "application/json", http.StatusForbidden},
		{"cross-site text/plain post", "POST", "http://127.0.0.1:4317/api/items", "text/plain", http.StatusUnsupportedMediaType},
		{"ipv6 loopback reads", "GET", "http://[::1]:4317/api/items", "", http.StatusOK},
		{"uppercase localhost reads", "GET", "http://LOCALHOST:4317/api/items", "", http.StatusOK},
	} {
		req := httptest.NewRequest(tc.method, tc.url, strings.NewReader(`{"title":"x"}`))
		if tc.contentType != "" {
			req.Header.Set("content-type", tc.contentType)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}
