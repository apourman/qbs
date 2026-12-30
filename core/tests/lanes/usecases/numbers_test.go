package usecases_test

import (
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
