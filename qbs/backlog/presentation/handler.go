// Package presentation serves a project's backlog as a small local web app
// and runs the qbs backlog commands.
package presentation

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"html"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"

	backlog "github.com/apourman/qbs/qbs/backlog/domain"
	app "github.com/apourman/qbs/qbs/backlog/usecases"
)

//go:embed index.html
var page []byte

// Handler serves the backlog UI and its JSON API for items, headed with the
// project's name. Items embed images from assets as assets/<file>; specs holds
// <area>/spec.md for the areas items link to.
func Handler(project string, items app.Service, assets, specs fs.FS) http.Handler {
	mux := http.NewServeMux()
	rendered := bytes.ReplaceAll(page, []byte("__PROJECT__"), []byte(html.EscapeString(project)))
	// The page reads these paths itself, so links and refreshes restore a view.
	for _, route := range []string{"GET /{$}", "GET /new", "GET /new/", "GET /items/"} {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("content-type", "text/html; charset=utf-8")
			_, _ = w.Write(rendered)
		})
	}
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServerFS(assets)))
	mux.HandleFunc("GET /specs/{area}/spec.md", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, specs, r.PathValue("area")+"/spec.md")
	})
	mux.HandleFunc("GET /api/specs", func(w http.ResponseWriter, r *http.Request) {
		files, _ := fs.Glob(specs, "*/spec.md")
		areas := []string{}
		for _, f := range files {
			area, _, _ := strings.Cut(f, "/")
			areas = append(areas, area)
		}
		send(w, http.StatusOK, areas)
	})
	mux.HandleFunc("GET /api/items", func(w http.ResponseWriter, r *http.Request) {
		list, err := items.List()
		reply(w, http.StatusOK, list, err)
	})
	mux.HandleFunc("POST /api/items", func(w http.ResponseWriter, r *http.Request) {
		var item backlog.Item
		if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		item, err := items.Create(item)
		reply(w, http.StatusCreated, item, err)
	})
	mux.HandleFunc("PUT /api/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		var changes backlog.Item
		if err := json.NewDecoder(r.Body).Decode(&changes); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		item, err := items.Update(r.PathValue("id"), changes)
		if errors.Is(err, fs.ErrNotExist) {
			fail(w, http.StatusNotFound, "not found")
			return
		}
		reply(w, http.StatusOK, item, err)
	})
	return localOnly(mux)
}

// localOnly refuses what another website could make the user's browser send:
// a request under a non-loopback Host (DNS rebinding), or a write that is not
// JSON (browsers send text/plain cross-site without asking the server first).
// It also caps write bodies at 1 MiB.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := (&url.URL{Host: r.Host}).Hostname()
		if ip := net.ParseIP(host); !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
			fail(w, http.StatusForbidden, "open the backlog at localhost")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if t, _, _ := mime.ParseMediaType(r.Header.Get("content-type")); t != "application/json" {
				fail(w, http.StatusUnsupportedMediaType, "send JSON")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		next.ServeHTTP(w, r)
	})
}

// reply sends body with status, or the status err maps to.
func reply(w http.ResponseWriter, status int, body any, err error) {
	switch {
	case err == nil:
		send(w, status, body)
	case errors.Is(err, backlog.ErrNoTitle):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, app.ErrConflict):
		fail(w, http.StatusConflict, err.Error())
	default:
		fail(w, http.StatusInternalServerError, err.Error())
	}
}

func send(w http.ResponseWriter, status int, body any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, status int, msg string) {
	send(w, status, map[string]string{"error": msg})
}
