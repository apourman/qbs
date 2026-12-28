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
	"net/http"
	"strings"

	backlog "github.com/apourman/qbs/qbs/backlog/domain"
	app "github.com/apourman/qbs/qbs/backlog/usecases"
	web "github.com/apourman/qbs/qbs/shared/presentation"
)

//go:embed index.html
var page []byte

// Handler serves the backlog UI and its JSON API for items, headed with the
// project's name. base is the path the page is reached at, ending in a slash;
// whoever mounts the handler below / strips it from requests. home is the
// project's own page, or "" when there is none. Items embed
// images from assets as assets/<file>; specs holds <area>/spec.md for the areas
// items link to.
func Handler(project, base, home string, items app.Service, assets, specs fs.FS) http.Handler {
	mux := http.NewServeMux()
	web.Assets(mux)
	rendered := bytes.ReplaceAll(page, []byte("__PROJECT__"), []byte(html.EscapeString(project)))
	rendered = bytes.ReplaceAll(rendered, []byte("__BASE__"), []byte(html.EscapeString(base)))
	link := "" // which leaves the name without one
	if home != "" {
		link = `href="` + html.EscapeString(home) + `" title="The project's page"`
	}
	rendered = bytes.ReplaceAll(rendered, []byte("__HOME__"), []byte(link))
	// The page reads these paths itself, so links and refreshes restore a view.
	for _, route := range []string{"GET /{$}", "GET /new", "GET /new/", "GET /items/"} {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("content-type", "text/html; charset=utf-8")
			_, _ = w.Write(rendered)
		})
	}
	files := http.StripPrefix("/assets/", http.FileServerFS(assets))
	mux.HandleFunc("GET /assets/", func(w http.ResponseWriter, r *http.Request) {
		web.Sandbox(w)
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /specs/{area}/spec.md", func(w http.ResponseWriter, r *http.Request) {
		// Where no system says what .md is, it would be guessed, maybe as HTML.
		web.Sandbox(w)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeFileFS(w, r, specs, r.PathValue("area")+"/spec.md")
	})
	mux.HandleFunc("GET /api/specs", func(w http.ResponseWriter, r *http.Request) {
		files, _ := fs.Glob(specs, "*/spec.md")
		areas := []string{}
		for _, f := range files {
			if _, err := fs.Stat(specs, f); err != nil {
				continue // a link out of specs, which would not open
			}
			area, _, _ := strings.Cut(f, "/")
			areas = append(areas, area)
		}
		web.Send(w, http.StatusOK, areas)
	})
	mux.HandleFunc("GET /api/items", func(w http.ResponseWriter, r *http.Request) {
		list, err := items.List()
		problem := ""
		if list != nil && err != nil {
			problem, err = err.Error(), nil
		}
		reply(w, http.StatusOK, map[string]any{"items": list, "problem": problem}, err)
	})
	mux.HandleFunc("POST /api/items", func(w http.ResponseWriter, r *http.Request) {
		var item backlog.Item
		if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
			web.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		item, err := items.Create(item)
		reply(w, http.StatusCreated, item, err)
	})
	mux.HandleFunc("PUT /api/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		var changes backlog.Item
		if err := json.NewDecoder(r.Body).Decode(&changes); err != nil {
			web.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		item, err := items.Update(r.PathValue("id"), changes)
		if errors.Is(err, fs.ErrNotExist) {
			web.Fail(w, http.StatusNotFound, "not found")
			return
		}
		reply(w, http.StatusOK, item, err)
	})
	return web.LocalOnly(mux)
}

// reply sends body with status, or the status err maps to.
func reply(w http.ResponseWriter, status int, body any, err error) {
	switch {
	case err == nil:
		web.Send(w, status, body)
	case errors.Is(err, backlog.ErrNoTitle):
		web.Fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, app.ErrConflict):
		web.Fail(w, http.StatusConflict, err.Error())
	default:
		web.Fail(w, http.StatusInternalServerError, err.Error())
	}
}
