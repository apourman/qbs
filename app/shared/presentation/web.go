// Package presentation holds what qbs's local web pages share: styles, the
// Markdown renderer, JSON replies and the guard that keeps them local.
package presentation

import (
	"embed"
	"encoding/json"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
)

//go:embed ui.css markdown.js icon.png
var assets embed.FS

// Icon is qbs's icon, a PNG of 256 pixels.
//
//go:embed icon.png
var Icon []byte

// Assets adds the shared ui.css, markdown.js and icon.png to mux.
func Assets(mux *http.ServeMux) {
	files := http.FileServerFS(assets)
	mux.Handle("GET /ui.css", files)
	mux.Handle("GET /markdown.js", files)
	mux.Handle("GET /icon.png", files)
}

// LocalOnly refuses what another website could make the user's browser send:
// a request under a non-loopback Host (DNS rebinding), or a write that is not
// JSON (browsers send text/plain cross-site without asking the server first).
// It also caps write bodies at 16 MiB, which a note of the largest size
// qbs reads fits in as JSON, and lets no other website show a page inside
// its own, where it could trick the user into pressing a button.
func LocalOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := (&url.URL{Host: r.Host}).Hostname()
		// A name under localhost means this computer too, and nobody can register one.
		name := "." + strings.ToLower(host)
		if ip := net.ParseIP(host); !strings.HasSuffix(name, ".localhost") && (ip == nil || !ip.IsLoopback()) {
			Fail(w, http.StatusForbidden, "open this page at localhost")
			return
		}
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if t, _, _ := mime.ParseMediaType(r.Header.Get("content-type")); t != "application/json" {
				Fail(w, http.StatusUnsupportedMediaType, "send JSON")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
		}
		next.ServeHTTP(w, r)
	})
}

// Sandbox marks the answer as one of the user's own files. A page among them may
// run its scripts, but gets an origin of its own, so they cannot read notes or
// change anything here.
func Sandbox(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

// Send writes body as JSON with status.
func Send(w http.ResponseWriter, status int, body any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Fail writes msg as a JSON error with status.
func Fail(w http.ResponseWriter, status int, msg string) {
	Send(w, status, map[string]string{"error": msg})
}
