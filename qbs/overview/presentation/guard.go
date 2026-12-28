package presentation

import (
	"crypto/rand"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	overview "github.com/apourman/qbs/qbs/overview/domain"
	web "github.com/apourman/qbs/qbs/shared/presentation"
)

// host is the name the page has in a browser, which takes any name under localhost
// for this computer. Cookies ignore ports, so under plain localhost every other page
// served on this computer would be sent the pass.
const host = "qbs.localhost"

// guard lets in only browsers that qbs opened, with a ticket that works once and a
// cookie from then on. Without it, any program or user on this computer could use the
// page, which can read every note and create repositories.
//
// A browser's pass is good only until qbs stops. Whoever takes the port after that is
// sent it by a page left open, and must not be able to use it later.
type guard struct {
	key     overview.Key // the user's, which signs tickets
	run     overview.Key // for what this run hands out
	port    string
	started time.Time
	next    http.Handler

	mutex sync.Mutex
	used  map[string]time.Time // each used ticket, until it would have run out
}

func newGuard(key overview.Key, port string, started time.Time, next http.Handler) *guard {
	return &guard{key: key, run: overview.Key(rand.Text() + rand.Text()), port: port, started: started, next: next, used: map[string]time.Time{}}
}

func (g *guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.EscapedPath()
	if path == "/api/app" || path == "/api/stop" {
		g.another(w, r)
		return
	}
	if file, ok := g.file(path); ok {
		inner := r.Clone(r.Context())
		inner.URL = file
		g.next.ServeHTTP(w, inner)
		return
	}
	cookie, err := r.Cookie("qbs-" + g.port)
	in := err == nil && overview.Same(cookie.Value, g.run.Pass())
	isPage := r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html")
	name, _, err := net.SplitHostPort(r.Host)
	if !in && isPage && err == nil && name != host {
		// The pass, if there is one, belongs to the other name.
		g.redirect(w, r, *r.URL)
		return
	}
	if query := r.URL.Query(); isPage && query.Has("ticket") {
		if g.take(query.Get("ticket")) {
			in = true
			http.SetCookie(w, &http.Cookie{Name: "qbs-" + g.port, Value: g.run.Pass(), Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		}
		if in {
			query.Del("ticket")
			to := *r.URL
			to.RawQuery = query.Encode()
			g.redirect(w, r, to)
			return
		}
	}
	if !in {
		refuse(w, isPage)
		return
	}
	if rest, ok := strings.CutPrefix(path, "/open/"); ok {
		// A link from an artifact page to a file outside its folder.
		_, rest, _ = strings.Cut(rest, "/")
		http.Redirect(w, r, "/files/"+rest, http.StatusSeeOther)
		return
	}
	// An artifact page has an origin of its own, so its pictures and styles are asked
	// for without the pass. Under this address they need none.
	if rest, ok := strings.CutPrefix(path, "/files/"); ok && strings.HasSuffix(strings.ToLower(path), ".html") {
		if project, folder, ok := folderOf(rest); ok {
			http.Redirect(w, r, "/open/"+g.run.Files(project, folder)+"/"+rest, http.StatusSeeOther)
			return
		}
	}
	g.next.ServeHTTP(w, r)
}

// folderOf returns the project and the folder that path, below /files/, is in. What
// Claude remembers is no folder a page may open.
func folderOf(path string) (project, folder string, ok bool) {
	parts := strings.SplitN(path, "/", 3)
	if len(parts) < 3 {
		return "", "", false
	}
	project, err := url.PathUnescape(parts[0])
	return project, parts[1], err == nil && slices.Contains(overview.Folders, parts[1])
}

// file returns where the app has the file at path, an address below /open/ whose
// signature opens the file's folder.
func (g *guard) file(path string) (*url.URL, bool) {
	rest, ok := strings.CutPrefix(path, "/open/")
	if !ok {
		return nil, false
	}
	sign, rest, _ := strings.Cut(rest, "/")
	project, folder, ok := folderOf(rest)
	if !ok || !overview.Same(sign, g.run.Files(project, folder)) {
		return nil, false
	}
	to, err := url.Parse("/files/" + rest)
	return to, err == nil
}

// another answers a qbs that shares the key, and proves that this one does.
func (g *guard) another(w http.ResponseWriter, r *http.Request) {
	request := r.Method + " " + r.URL.Path
	once, sign, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "qbs "), ".")
	if !overview.Same(sign, g.key.Asks(request, g.port, once)) {
		refuse(w, false)
		return
	}
	w.Header().Set("X-Qbs-Answer", g.key.Answers(request, g.port, once))
	g.next.ServeHTTP(w, r)
}

// take uses ticket up. It returns false for one that is no good or was used before.
func (g *guard) take(ticket string) bool {
	now := time.Now()
	until, ok := g.key.Admits(ticket, g.port, g.started, now)
	if !ok {
		return false
	}
	g.mutex.Lock()
	defer g.mutex.Unlock()
	for old, until := range g.used {
		if now.After(until) {
			delete(g.used, old)
		}
	}
	if _, used := g.used[ticket]; used {
		return false
	}
	g.used[ticket] = until
	return true
}

// redirect leads to the path and query of to, always on this app.
func (g *guard) redirect(w http.ResponseWriter, r *http.Request, to url.URL) {
	to.Scheme, to.Host = "http", net.JoinHostPort(host, g.port)
	http.Redirect(w, r, to.String(), http.StatusSeeOther)
}

const refusal = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Open qbs</title>
<style>:root { color-scheme:light dark; } body { font:15px/1.6 "Segoe UI", system-ui, sans-serif; max-width:34rem; margin:18vh auto; padding:0 20px; } h1 { font-size:24px; }</style>
<h1>Open qbs from its icon</h1>
<p>This browser has not been let in yet. Open qbs from its icon, or run <code>qbs app</code> in a terminal and use the address it prints.</p>
<p>It works this way so that other programs and people on this computer cannot read your projects.</p></html>`

func refuse(w http.ResponseWriter, isPage bool) {
	if !isPage {
		web.Fail(w, http.StatusForbidden, "this browser has not been let in; open qbs from its icon")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(refusal))
}
