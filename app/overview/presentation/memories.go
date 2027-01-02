package presentation

import (
	"encoding/json"
	"net/http"

	web "github.com/apourman/qbs/app/shared/presentation"
	notes "github.com/apourman/qbs/core/notes/domain"
	moving "github.com/apourman/qbs/core/notes/usecases"
)

// The use cases about where Claude keeps what it remembers. Each takes the folder of the
// project's code.
type (
	// ShowMemories says where that is, and what a change would do.
	ShowMemories interface {
		Execute(project string) (moving.ShownMemories, error)
	}
	// KeepMemories has Claude keep it with the project's notes.
	KeepMemories interface {
		Execute(project string) (moving.KeptMemories, error)
	}
	// UseOldMemories puts Claude's settings back.
	UseOldMemories interface {
		Execute(project string) (moving.OldMemories, error)
	}
	// LetOldMemoriesGo deletes the folder they were copied from.
	LetOldMemoriesGo interface {
		Execute(moving.LetOldMemoriesGoInput) (moving.LetGo, error)
	}
)

// MemoryKeeper is about the memories of one project.
type MemoryKeeper struct {
	ShowMemories     ShowMemories
	KeepMemories     KeepMemories
	UseOldMemories   UseOldMemories
	LetOldMemoriesGo LetOldMemoriesGo
}

// settingView is a line for a settings file, with ~ for the home directory in file and was.
type settingView struct {
	File string `json:"file"`
	New  bool   `json:"new"`
	Line string `json:"line"`
	Was  string `json:"was"`
	Git  bool   `json:"git"`
}

// memoriesView is where a project's memories are, with ~ for the home directory.
type memoriesView struct {
	State    notes.MemoryState `json:"state"`
	Now      string            `json:"now"`
	Home     string            `json:"home"`
	Old      string            `json:"old"`
	Deletes  bool              `json:"canDelete"`
	ForAll   bool              `json:"forAll"`
	Unseen   bool              `json:"unseen"`
	Others   []string          `json:"others"`
	Linked   bool              `json:"linked"`
	Files    int               `json:"files"`
	Bytes    int64             `json:"bytes"`
	Changed  []string          `json:"changed"`
	Missing  []string          `json:"missing"`
	Settings []settingView     `json:"settings"`
	Back     bool              `json:"back"`
	Working  bool              `json:"working"`
	Refusal  string            `json:"refusal"`
}

// memoriesDone is what came of a change to that: Refusal, or what was counted.
type memoriesDone struct {
	Refusal  string   `json:"refusal"`
	Compared int      `json:"compared,omitempty"`
	Brought  int      `json:"brought,omitempty"`
	Left     []string `json:"left,omitempty"`
	Others   []string `json:"others,omitempty"`
}

// addMemories adds what is about the memories to mux.
func addMemories(mux *http.ServeMux, page Page) {
	mux.Handle("GET /memories.js", http.FileServerFS(scripts))
	mux.HandleFunc("GET /api/memories/{project}", func(w http.ResponseWriter, r *http.Request) {
		code, keeper, err := page.Memories(r.PathValue("project"))
		if err != nil {
			fail(w, err)
			return
		}
		m, err := keeper.ShowMemories.Execute(code)
		if err != nil {
			fail(w, err)
			return
		}
		web.Send(w, http.StatusOK, memoriesView{
			m.State, short(m.Now), short(m.Home), short(m.Old), m.CanDelete, m.ForAll, m.Unseen, views(m.Others, short), m.Linked, m.Files, m.Bytes,
			append([]string{}, m.Changed...), append([]string{}, m.Missing...),
			views(m.Settings, func(s notes.Setting) settingView {
				return settingView{short(s.File), s.New, s.Line, short(s.Was), s.ForGit}
			}), m.Back, m.Working, brief(m.Refusal),
		})
	})
	for does, execute := range map[string]func(keeper MemoryKeeper, code string, missing []string) (memoriesDone, error){
		"keep": func(keeper MemoryKeeper, code string, _ []string) (memoriesDone, error) {
			k, err := keeper.KeepMemories.Execute(code)
			return memoriesDone{Refusal: k.Refusal, Compared: k.Compared}, err
		},
		"back": func(keeper MemoryKeeper, code string, _ []string) (memoriesDone, error) {
			b, err := keeper.UseOldMemories.Execute(code)
			return memoriesDone{Refusal: b.Refusal, Brought: b.Brought, Left: b.Left, Others: views(b.Others, short)}, err
		},
		"delete-old": func(keeper MemoryKeeper, code string, missing []string) (memoriesDone, error) {
			g, err := keeper.LetOldMemoriesGo.Execute(moving.LetOldMemoriesGoInput{Project: code, Missing: missing})
			return memoriesDone{Refusal: g.Refusal, Brought: g.Brought}, err
		},
	} {
		mux.HandleFunc("POST /api/memories/{project}/"+does, func(w http.ResponseWriter, r *http.Request) {
			// Missing are the memories that the user was shown as going for good.
			var body struct{ Missing []string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				web.Fail(w, http.StatusBadRequest, "this is not a change")
				return
			}
			// The notes stay where they are meanwhile, and a second press waits.
			page.Changing.Lock()
			defer page.Changing.Unlock()
			code, keeper, err := page.Memories(r.PathValue("project"))
			if err != nil {
				fail(w, err)
				return
			}
			done, err := execute(keeper, code, body.Missing)
			if err != nil {
				web.Fail(w, http.StatusInternalServerError, brief(err.Error()))
				return
			}
			done.Refusal = brief(done.Refusal)
			web.Send(w, http.StatusOK, done)
		})
	}
}
