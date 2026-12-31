package data

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// asker puts questions to Claude's own command about itself. It answers them on the connection
// that it is talked to on, without asking a model, and it costs no tokens. get_usage, which has
// the counts and the plan's limits, is marked experimental by its makers: whatever it answers in
// a form that is not known here is left out.
type asker struct {
	mu   sync.Mutex
	last int
	// waiting has what was asked and not answered yet, by the number of the question.
	waiting map[string]string
	answer  chan struct{}
	// counted is what Claude had counted when it was asked last, for the conversation and so
	// also for what earlier runs of its command did with it. Only what comes after the first
	// answer is new.
	counted  lanes.Spent
	counting bool
}

// patience is how long qbs waits for answers before it closes the connection.
const patience = 10 * time.Second

// question returns the line that asks it, and keeps that an answer is due.
func (a *asker) question(subtype string, more object) object {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.last++
	id := "qbs-" + strconv.Itoa(a.last)
	if a.waiting == nil {
		a.waiting = map[string]string{}
	}
	a.waiting[id] = subtype
	request := object{"subtype": subtype}
	if subtype == "get_context_usage" {
		// Claude otherwise has its maker count each part of the conversation, one request each.
		request["detail"] = "summary"
	}
	for key, value := range more {
		request[key] = value
	}
	return object{"type": "control_request", "request_id": id, "request": request}
}

// open reports whether a question of this kind is not answered yet.
func (a *asker) open(subtype string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, asked := range a.waiting {
		if asked == subtype {
			return true
		}
	}
	return false
}

// wait returns when every question is answered, or when that takes too long.
func (a *asker) wait(ctx context.Context) {
	ctx, over := context.WithTimeout(ctx, patience)
	defer over()
	for {
		a.mu.Lock()
		due, answer := len(a.waiting), make(chan struct{})
		a.answer = answer
		a.mu.Unlock()
		if due == 0 {
			return
		}
		select {
		case <-answer:
		case <-ctx.Done():
			return
		}
	}
}

// count returns what of spent, the totals of the conversation, was not counted yet. The caller
// holds mu.
func (a *asker) count(spent lanes.Spent) lanes.Spent {
	used := spent.Since(a.counted)
	a.counted = a.counted.Add(used) // never less, so that an older total counts nothing twice
	return used
}

// turned takes the totals that stand on the line with which a turn ends, and returns what of
// them is new. They come also when the connection closed before qbs could ask. Before the first
// answer it is not known what an earlier run counted, so nothing is new.
func (a *asker) turned(spent lanes.Spent) lanes.Spent {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.counting {
		return nil
	}
	return a.count(spent)
}

// answered takes one answer, and returns what it says, or nil. done is to be called when that
// was passed on: until then the answer counts as due.
func (a *asker) answered(id string, ok bool, response json.RawMessage) (measure *lanes.Measure, done func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	asked, mine := a.waiting[id]
	done = func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.waiting, id)
		if a.answer != nil {
			close(a.answer)
			a.answer = nil
		}
	}
	if !mine {
		return nil, done
	}
	switch asked {
	case "get_usage":
		spent, plan := usage(ok, response)
		measure = &lanes.Measure{Plan: &plan}
		switch {
		case spent == nil:
		case a.counting:
			measure.Used = a.count(spent)
		default:
			a.counted, a.counting = spent, true
		}
	case "get_settings":
		var said struct {
			Applied struct{ Model, Effort string }
		}
		if ok && json.Unmarshal(response, &said) == nil && said.Applied.Model != "" {
			measure = &lanes.Measure{Running: lanes.Running{Model: said.Applied.Model, Effort: said.Applied.Effort}}
		}
	case "get_context_usage":
		var said struct{ TotalTokens, MaxTokens int }
		if ok && json.Unmarshal(response, &said) == nil && said.MaxTokens > 0 {
			measure = &lanes.Measure{Running: lanes.Running{Context: lanes.Context{Used: said.TotalTokens, Window: said.MaxTokens}}}
		}
	case "list_models":
		var said struct {
			Models []struct {
				Value, ResolvedModel  string
				SupportsEffort        bool
				SupportedEffortLevels []string
			}
		}
		if ok && json.Unmarshal(response, &said) == nil {
			measure = &lanes.Measure{}
			for _, model := range said.Models {
				if model.Value == "" || model.ResolvedModel == "" {
					continue
				}
				offer := lanes.Offer{Value: model.Value, Model: model.ResolvedModel}
				if model.SupportsEffort {
					offer.Efforts = model.SupportedEffortLevels
				}
				measure.Offers = append(measure.Offers, offer)
			}
		}
	}
	return measure, done
}

// totals reads the tokens of each model as Claude writes them, or returns nil when they are not
// there. The money beside them is read by nothing here.
func totals(said json.RawMessage) (spent lanes.Spent) {
	var models map[string]struct {
		InputTokens, OutputTokens, CacheReadInputTokens, CacheCreationInputTokens int
	}
	if json.Unmarshal(said, &models) != nil || models == nil {
		return nil
	}
	spent = lanes.Spent{}
	for model, t := range models {
		spent[model] = lanes.Tokens{In: t.InputTokens, Out: t.OutputTokens, CacheRead: t.CacheReadInputTokens, CacheWritten: t.CacheCreationInputTokens}
	}
	return spent
}

// usage reads an answer to get_usage. spent is nil when it has no counts.
func usage(ok bool, response json.RawMessage) (spent lanes.Spent, plan lanes.Plan) {
	plan = lanes.Plan{State: lanes.PlanUnknown, At: time.Now()}
	var said struct {
		Session struct {
			Models json.RawMessage `json:"model_usage"`
		}
		Name      string          `json:"subscription_type"`
		Available *bool           `json:"rate_limits_available"`
		Limits    json.RawMessage `json:"rate_limits"`
	}
	if !ok || json.Unmarshal(response, &said) != nil {
		return nil, plan
	}
	spent = totals(said.Session.Models)
	switch {
	case said.Available == nil:
	case !*said.Available:
		plan.State = lanes.PlanNone
	default:
		if limits := limits(said.Limits); len(limits) > 0 {
			plan.State, plan.Name, plan.Limits = lanes.PlanKnown, said.Name, limits
		}
	}
	return spent, plan
}

// limits reads those of the plan, which Claude passes on as its maker sent them: as rows, or as
// one value for each of the known windows.
func limits(said json.RawMessage) (found []lanes.Limit) {
	var rows struct {
		Limits []struct {
			Kind    string
			Percent *float64
			Resets  string `json:"resets_at"`
			Scope   struct {
				Model struct {
					Name string `json:"display_name"`
				}
				Surface string
			}
		}
	}
	// A time in another form is left out, like a null.
	at := func(text string) time.Time {
		parsed, _ := time.Parse(time.RFC3339, text)
		return parsed
	}
	if json.Unmarshal(said, &rows) == nil {
		for _, row := range rows.Limits {
			if row.Percent == nil {
				continue
			}
			limit := lanes.Limit{Window: lanes.Week, Used: *row.Percent, Resets: at(row.Resets)}
			switch row.Kind {
			case "session":
				limit.Window = lanes.Session
			case "weekly_all":
			case "weekly_scoped":
				if limit.For = row.Scope.Model.Name; limit.For == "" {
					limit.For = row.Scope.Surface
				}
				if limit.For == "" {
					continue
				}
			default:
				continue
			}
			found = append(found, limit)
		}
	}
	if len(found) > 0 {
		return found
	}
	var windows map[string]json.RawMessage
	_ = json.Unmarshal(said, &windows)
	for _, window := range []struct {
		name  string
		limit lanes.Limit
	}{
		{"five_hour", lanes.Limit{Window: lanes.Session}},
		{"seven_day", lanes.Limit{Window: lanes.Week}},
		{"seven_day_opus", lanes.Limit{Window: lanes.Week, For: "Opus"}},
		{"seven_day_sonnet", lanes.Limit{Window: lanes.Week, For: "Sonnet"}},
	} {
		var said struct {
			Utilization *float64
			Resets      string `json:"resets_at"`
		}
		if json.Unmarshal(windows[window.name], &said) == nil && said.Utilization != nil {
			window.limit.Used, window.limit.Resets = *said.Utilization, at(said.Resets)
			found = append(found, window.limit)
		}
	}
	return found
}
