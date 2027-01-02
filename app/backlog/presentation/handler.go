// Package presentation serves a project's backlog as a small local web app.
package presentation

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html"
	"io/fs"
	"net/http"
	"strings"

	web "github.com/apourman/qbs/app/shared/presentation"
	backlog "github.com/apourman/qbs/core/backlog/domain"
	app "github.com/apourman/qbs/core/backlog/usecases"
)

//go:embed index.html
var index []byte

// Handler serves the backlog UI and its JSON API, headed with the project's name. base is
// the path the page is reached at, ending in a slash; whoever mounts the handler below /
// strips it from requests. home is the project's own page, or "" when there is none.
func (b Board) Handler(project, base, home string) http.Handler {
	mux := http.NewServeMux()
	web.Assets(mux)
	rendered := bytes.ReplaceAll(index, []byte("__PROJECT__"), []byte(html.EscapeString(project)))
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
	files := http.StripPrefix("/assets/", http.FileServerFS(opens(b.GetAsset.Execute)))
	mux.HandleFunc("GET /assets/", func(w http.ResponseWriter, r *http.Request) {
		web.Sandbox(w)
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /specs/{area}/spec.md", func(w http.ResponseWriter, r *http.Request) {
		// Where no system says what .md is, it would be guessed, maybe as HTML.
		web.Sandbox(w)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		// The name keeps the area in it: net/http drops a leading slash, as an encoded one leaves.
		specs := opens(func(name string) (fs.File, error) { return b.GetSpec.Execute(strings.TrimSuffix(name, "/spec.md")) })
		http.ServeFileFS(w, r, specs, r.PathValue("area")+"/spec.md")
	})
	mux.HandleFunc("GET /api/specs", func(w http.ResponseWriter, r *http.Request) {
		web.Send(w, http.StatusOK, b.ListSpecs.Execute())
	})
	mux.HandleFunc("GET /api/items", func(w http.ResponseWriter, r *http.Request) {
		items, err := b.ListItems.Execute()
		if items == nil && err != nil {
			web.Fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		list := listView{Items: make([]itemView, len(items))}
		for i, item := range items {
			list.Items[i] = itemView(item)
		}
		if err != nil {
			list.Problem = err.Error()
		}
		web.Send(w, http.StatusOK, list)
	})
	mux.HandleFunc("POST /api/items", func(w http.ResponseWriter, r *http.Request) {
		var item itemView
		if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
			web.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		created, err := b.CreateItem.Execute(backlog.Item(item))
		reply(w, http.StatusCreated, created.Item, created.Refusal, err)
	})
	mux.HandleFunc("PUT /api/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		var changes itemView
		if err := json.NewDecoder(r.Body).Decode(&changes); err != nil {
			web.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		updated, err := b.UpdateItem.Execute(app.UpdateItemInput{ID: r.PathValue("id"), Changes: backlog.Item(changes)})
		reply(w, http.StatusOK, updated.Item, updated.Refusal, err)
	})
	return web.LocalOnly(mux)
}

// refused is the status each refusal is sent with.
var refused = map[backlog.Refusal]int{
	backlog.NoTitle:   http.StatusBadRequest,
	backlog.Unknown:   http.StatusNotFound,
	backlog.Stale:     http.StatusConflict,
	backlog.BadField:  http.StatusBadRequest,
	backlog.AtWork:    http.StatusConflict,
	backlog.Unchecked: http.StatusConflict,
}

// reply sends the saved item with status, or why it was not saved.
func reply(w http.ResponseWriter, status int, item backlog.Item, refusal backlog.Refusal, err error) {
	switch {
	case err != nil:
		web.Fail(w, http.StatusInternalServerError, err.Error())
	case refusal != "":
		web.Fail(w, refused[refusal], string(refusal))
	default:
		web.Send(w, status, itemView(item))
	}
}
