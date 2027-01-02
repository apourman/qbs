package usecases_test

import (
	"context"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

// counted keeps one chat, one account and one day's counts.
type counted struct {
	lanes.Lanes
	chat    lanes.Chat
	account lanes.Account
	counts  lanes.Counts
}

func (c *counted) Chat(lanes.Project) (lanes.Chat, error) { return c.chat, nil }
func (c *counted) UpdateChat(_ lanes.Project, change func(*lanes.Chat)) (lanes.Chat, error) {
	change(&c.chat)
	return c.chat, nil
}
func (c *counted) Account(string) (lanes.Account, error)       { return c.account, nil }
func (c *counted) Counted(lanes.Project) (lanes.Counts, error) { return c.counts, nil }

type talker struct{ lanes.Talker }

func (talker) Name() string { return "Claude" }

func TestAChoiceIsKeptOnlyWhenTheAgentOfferedIt(t *testing.T) {
	kept := &counted{account: lanes.Account{Offers: []lanes.Offer{{Value: "sonnet", Model: "claude-sonnet-5-5", Efforts: []string{"high"}}}}}
	choose := usecases.NewChooseModelUseCase(kept, talker{})
	if refusal, err := choose.Execute(usecases.ChooseModelInput{Project: harbor, Choice: lanes.Choice{Model: "nonsense"}}); err != nil || refusal == "" || kept.chat.Chosen != (lanes.Choice{}) {
		t.Errorf("a model that there is not: %q %v, and %+v is kept", refusal, err, kept.chat.Chosen)
	}
	want := lanes.Choice{Model: "sonnet", Effort: "high"}
	if refusal, err := choose.Execute(usecases.ChooseModelInput{Project: harbor, Choice: want}); err != nil || refusal != "" || kept.chat.Chosen != want {
		t.Errorf("a model that there is: %q %v, and %+v is kept", refusal, err, kept.chat.Chosen)
	}
}

func TestOnlyTodaysTokensShow(t *testing.T) {
	kept := &counted{counts: lanes.Counts{Day: time.Now().AddDate(0, 0, -1).Format(time.DateOnly), Spent: lanes.Spent{"a": {In: 1}}}}
	show := usecases.NewShowNumbersUseCase(kept, talker{})
	shown, err := show.Execute(harbor)
	if err != nil || len(shown.Today) != 0 || shown.Agent != "Claude" {
		t.Errorf("it shows %+v of yesterday, %v", shown.Today, err)
	}
	kept.counts.Day = time.Now().Format(time.DateOnly)
	if shown, err = show.Execute(harbor); err != nil || shown.Today["a"] != (lanes.Tokens{In: 1}) {
		t.Errorf("it shows %+v of today, %v", shown.Today, err)
	}
}

func (c *counted) Count(_ lanes.Project, change func(*lanes.Counts)) error {
	change(&c.counts)
	return nil
}
func (c *counted) UpdateAccount(_ string, change func(*lanes.Account)) error {
	change(&c.account)
	return nil
}

// said are the answers of an agent's command: the model and the plan, and then only counts.
var said = []lanes.Measure{
	{Running: lanes.Running{Model: "m", Effort: "high"}, Plan: &lanes.Plan{State: lanes.PlanKnown}, Offers: []lanes.Offer{{Value: "m", Model: "m"}}},
	{Used: lanes.Spent{"m": {In: 2}}},
	{Used: lanes.Spent{"m": {In: 3}}},
}

func say(talk lanes.Talk) {
	for _, measure := range said {
		talk.Heard(lanes.Heard{Measure: &measure})
	}
}

// measuring is a chat that only answers about itself.
type measuring struct{ talker }

func (measuring) SignedIn(context.Context, string) (bool, error) { return true, nil }
func (measuring) Converse(_ context.Context, _ string, c lanes.Conversation) error {
	say(c.Talk)
	return nil
}

// counting is a worker that only answers about itself.
type counting struct{ agent }

func (c counting) Work(_ context.Context, _ string, talk lanes.Talk) error {
	say(talk)
	<-c.room.told
	return nil
}

// both keeps a worker, and what is counted.
type both struct {
	*memory
	tally *counted
}

func (b both) Count(p lanes.Project, change func(*lanes.Counts)) error {
	return b.tally.Count(p, change)
}
func (b both) UpdateAccount(name string, change func(*lanes.Account)) error {
	return b.tally.UpdateAccount(name, change)
}

func isKept(t *testing.T, who string, running lanes.Running, tally *counted) {
	t.Helper()
	if running.Model != "m" || running.Effort != "high" || tally.counts.On(time.Now())["m"] != (lanes.Tokens{In: 5}) ||
		tally.account.Plan.State != lanes.PlanKnown || len(tally.account.Offers) != 1 {
		t.Errorf("%s: it runs on %+v, and %+v and %+v are kept", who, running, tally.counts, tally.account)
	}
}

func TestWhatTheAgentSaysOfAChatAndAWorkerIsKept(t *testing.T) {
	chat := &counted{}
	run := usecases.NewRunChatUseCase(chat, &calls{}, &booth{}, measuring{}, noTools{})
	if err := run.Execute(t.Context(), usecases.RunChatInput{Project: harbor, Rung: make(chan struct{})}); err != nil {
		t.Fatal(err)
	}
	isKept(t, "a chat", chat.chat.Running, chat)

	r := &room{told: make(chan struct{}), there: true}
	worker := both{&memory{worker: lanes.Worker{ID: "1", State: lanes.Working}}, &counted{}}
	work := usecases.NewRunWorkerUseCase(worker, always{}, &bells{}, gitless{}, r, noDesk{}, lanes.Agents{counting{agent{room: r}}})
	if _, err := work.Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	isKept(t, "a worker", worker.worker.Running, worker.tally)
	if worker.worker.Tokens["m"] != (lanes.Tokens{In: 5}) {
		t.Errorf("the worker has %+v", worker.worker.Tokens)
	}
}
