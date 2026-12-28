package presentation

import (
	"net"
	"net/http"
	"net/url"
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
type guard struct {
	key  overview.Key
	port string
	next http.Handler

	mutex sync.Mutex
	used  map[string]time.Time // each used ticket, until it would have run out
}

func newGuard(key overview.Key, port string, next http.Handler) *guard {
	return &guard{key: key, port: port, next: next, used: map[string]time.Time{}}
}

func (g *guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.EscapedPath()
	if path == "/api/app" || path == "/api/stop" {
		g.another(w, r)
		return
	}
	if rest, ok := strings.CutPrefix(path, "/open/"); ok {
		g.files(w, r, rest)
		return
	}
	cookie, err := r.Cookie("qbs-" + g.port)
	in := err == nil && overview.Same(cookie.Value, g.key.Pass(g.port))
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
			http.SetCookie(w, &http.Cookie{Name: "qbs-" + g.port, Value: g.key.Pass(g.port), Path: "/", MaxAge: 30 * 24 * 60 * 60, HttpOnly: true, SameSite: http.SameSiteLaxMode})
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
	// An artifact page has an origin of its own, so its pictures and styles are asked
	// for without the pass. Under this address they need none.
	if rest, ok := strings.CutPrefix(path, "/files/"); ok && strings.HasSuffix(strings.ToLower(path), ".html") {
		project, _, _ := strings.Cut(rest, "/")
		if name, err := url.PathUnescape(project); err == nil {
			http.Redirect(w, r, "/open/"+g.key.Files(name)+"/"+rest, http.StatusSeeOther)
			return
		}
	}
	g.next.ServeHTTP(w, r)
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

// files serves rest, a signature and then a path in the files of its project.
func (g *guard) files(w http.ResponseWriter, r *http.Request, rest string) {
	sign, rest, _ := strings.Cut(rest, "/")
	project, _, _ := strings.Cut(rest, "/")
	name, err := url.PathUnescape(project)
	to, parseErr := url.Parse("/files/" + rest)
	if err != nil || parseErr != nil || !overview.Same(sign, g.key.Files(name)) {
		refuse(w, false)
		return
	}
	inner := r.Clone(r.Context())
	inner.URL = to
	g.next.ServeHTTP(w, inner)
}

// take uses ticket up. It returns false for one that is no good or was used before.
func (g *guard) take(ticket string) bool {
	now := time.Now()
	until, ok := g.key.Admits(ticket, g.port, now)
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
