package presentation

import (
	"maps"
	"slices"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
)

// numbersView is what the agent's command said. What it did not say is empty, and the page
// leaves it out.
type numbersView struct {
	Agent   string `json:"agent"`
	Model   string `json:"model"`
	Effort  string `json:"effort"`
	Context struct {
		Used   int `json:"used"`
		Window int `json:"window"`
	} `json:"context"`
	Chosen choiceView `json:"chosen"`
	// Next is what is chosen and holds from the next answer on.
	Next   choiceView   `json:"next"`
	Offers []offerView  `json:"offers"`
	Today  []tokensView `json:"today"`
	Plan   planView     `json:"plan"`
}

type choiceView struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type offerView struct {
	Value   string   `json:"value"`
	Model   string   `json:"model"`
	Efforts []string `json:"efforts"`
}

type tokensView struct {
	Model        string `json:"model"`
	In           int    `json:"in"`
	Out          int    `json:"out"`
	CacheRead    int    `json:"cacheRead"`
	CacheWritten int    `json:"cacheWritten"`
}

type planView struct {
	State  lanes.PlanState `json:"state"`
	Name   string          `json:"name"`
	Limits []limitView     `json:"limits"`
	At     time.Time       `json:"at"`
}

type limitView struct {
	Window lanes.Window `json:"window"`
	For    string       `json:"for"`
	Used   float64      `json:"used"`
	// Resets is left out where it is not known.
	Resets time.Time `json:"resets,omitzero"`
	Lapsed bool      `json:"lapsed"`
}

func viewSpent(spent lanes.Spent) []tokensView {
	return views(slices.Sorted(maps.Keys(spent)), func(model string) tokensView {
		t := spent[model]
		return tokensView{model, t.In, t.Out, t.CacheRead, t.CacheWritten}
	})
}

func viewNumbers(n workers.ShownNumbers) numbersView {
	view := numbersView{
		Agent: n.Agent, Model: n.Running.Model, Effort: n.Running.Effort, Chosen: choiceView(n.Chosen), Next: choiceView(n.Next),
		Offers: views(n.Offers, func(o lanes.Offer) offerView { return offerView{o.Value, o.Model, texts(o.Efforts)} }),
		Today:  viewSpent(n.Today),
		Plan: planView{n.Plan.State, n.Plan.Name, views(n.Plan.Limits, func(l lanes.Limit) limitView {
			return limitView{l.Window, l.For, l.Used, l.Resets, l.Lapsed(time.Now())}
		}), n.Plan.At},
	}
	view.Context.Used, view.Context.Window = n.Running.Context.Used, n.Running.Context.Window
	return view
}
