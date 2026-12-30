package data_test

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/lanes/data"
	"github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// answering is a sandbox with a Claude that answers questions about itself: get_usage with one
// of usage after another, and the last one from then on.
type answering struct {
	shared.Sandboxes
	usage []string
	// result is the line that ends each turn, or "" for one without counts. late says that it
	// comes only once nothing more is sent.
	result string
	late   bool
	// sent are the questions and messages that it was sent.
	sent []string
}

func (a *answering) Run(_ context.Context, _ string, command shared.SandboxCommand) error {
	say := json.NewEncoder(command.Out)
	result := json.RawMessage(cmp.Or(a.result, `{"type":"result","subtype":"success"}`))
	read := bufio.NewScanner(command.In)
	read.Buffer(nil, 1<<20)
	for read.Scan() {
		var line struct {
			Type      string
			RequestID string `json:"request_id"`
			Request   struct{ Subtype, Model string }
		}
		if err := json.Unmarshal(read.Bytes(), &line); err != nil {
			return err
		}
		if line.Type == "user" {
			a.sent = append(a.sent, "message")
			if err := say.Encode(json.RawMessage(`{"type":"user","message":{"content":"hi"},"isReplay":true}`)); err != nil {
				return err
			}
			if !a.late {
				if err := say.Encode(result); err != nil {
					return err
				}
			}
			continue
		}
		a.sent = append(a.sent, strings.TrimSpace(line.Request.Subtype+" "+line.Request.Model))
		response := `{}`
		switch line.Request.Subtype {
		case "get_usage":
			response, a.usage = a.usage[0], a.usage[min(1, len(a.usage)-1):]
		case "set_model":
			// Claude says what it did as a message of the user's, which is none.
			if err := say.Encode(json.RawMessage(`{"type":"user","message":{"content":"<local-command-stdout>Set model</local-command-stdout>"},"isReplay":true,"local_command_run":{"command":"model"}}`)); err != nil {
				return err
			}
		}
		if err := say.Encode(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": line.RequestID, "response": json.RawMessage(response)}}); err != nil {
			return err
		}
	}
	if a.late {
		return say.Encode(result)
	}
	return nil
}

// heard is what messages to a chat, one for each turn, make qbs hear of claude.
func heard(t *testing.T, claude *answering, chosen domain.Choice, messages ...string) (took int, used domain.Spent, plan domain.Plan) {
	t.Helper()
	if messages == nil {
		messages = []string{"hi"}
	}
	said, over, ready := 0, false, make(chan struct{}, len(messages))
	err := data.Claude{Sandboxes: claude}.Converse(t.Context(), "chat", domain.Conversation{Talk: domain.Talk{
		Chosen: func() domain.Choice { return chosen },
		// As qbs does, it says the next or that there is no more once a turn ended. Here it also
		// waits for the counts asked after that turn, so that the answers come in one order.
		Listen: func() (string, bool) {
			if said > 0 && !claude.late {
				<-ready
			}
			if said == len(messages) {
				return "", false
			}
			said++
			return messages[said-1], true
		},
		Heard: func(what domain.Heard) {
			if what.Took {
				took++
			}
			over = over || what.Ended
			if measure := what.Measure; measure != nil {
				used = used.Add(measure.Used)
				if measure.Plan != nil {
					plan = *measure.Plan
					if over {
						over = false
						ready <- struct{}{}
					}
				}
			}
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return took, used, plan
}

func TestThePlanIsReadInTheFormsThatAreKnown(t *testing.T) {
	for name, test := range map[string]struct {
		said   string
		state  domain.PlanState
		limits string
	}{
		"rows": {`{"rate_limits_available":true,"rate_limits":{"five_hour":{"utilization":99},"limits":[
			{"kind":"session","percent":12.5,"resets_at":"2027-01-02T10:00:00+00:00"},{"kind":"weekly_all","percent":0},
			{"kind":"weekly_scoped","percent":7,"scope":{"model":{"display_name":"Fable"}}},{"kind":"something_new","percent":3}]}}`,
			domain.PlanKnown, "session 12.5, week 0, week Fable 7"},
		"windows": {`{"rate_limits_available":true,"rate_limits":{"five_hour":{"utilization":18,"resets_at":null},"seven_day":{"utilization":54},"seven_day_opus":null,"seven_day_sonnet":{"utilization":3},"extra_usage":{"utilization":24}}}`,
			domain.PlanKnown, "session 18, week 54, week Sonnet 3"},
		"no plan":      {`{"rate_limits_available":false,"rate_limits":null}`, domain.PlanNone, ""},
		"not fetched":  {`{"rate_limits_available":true,"rate_limits":null}`, domain.PlanUnknown, ""},
		"another form": {`{"rate_limits_available":true,"rate_limits":{"limits":"lots","five_hour":"some"}}`, domain.PlanUnknown, ""},
		"nothing":      {`{}`, domain.PlanUnknown, ""},
		"not a word":   {`"no"`, domain.PlanUnknown, ""},
	} {
		_, _, plan := heard(t, &answering{usage: []string{test.said}}, domain.Choice{})
		var limits []string
		for _, l := range plan.Limits {
			number, _ := json.Marshal(l.Used)
			limits = append(limits, strings.Join(strings.Fields(string(l.Window)+" "+l.For+" "+string(number)), " "))
		}
		if got := strings.Join(limits, ", "); plan.State != test.state || got != test.limits {
			t.Errorf("%s: %q %q, not %q %q", name, plan.State, got, test.state, test.limits)
		}
	}
}

func TestOnlyWhatComesAfterTheFirstAnswerIsCounted(t *testing.T) {
	// The first answer has what earlier runs counted for the conversation.
	claude := &answering{usage: []string{
		`{"session":{"model_usage":{"claude-opus-5-5":{"inputTokens":1000,"outputTokens":50,"costUSD":1}}}}`,
		`{"session":{"model_usage":{"claude-opus-5-5":{"inputTokens":1500,"outputTokens":60,"cacheReadInputTokens":7},"claude-haiku-5-5":{"cacheCreationInputTokens":3}}}}`,
	}}
	_, used, _ := heard(t, claude, domain.Choice{})
	want := domain.Spent{"claude-opus-5-5": {In: 500, Out: 10, CacheRead: 7}, "claude-haiku-5-5": {CacheWritten: 3}}
	if len(used) != len(want) || used["claude-opus-5-5"] != want["claude-opus-5-5"] || used["claude-haiku-5-5"] != want["claude-haiku-5-5"] {
		t.Errorf("it counted %v", used)
	}
}

// A worker that is told something while it works can still be at that when qbs has nothing more
// to say, and can then not be asked any more.
func TestATurnThatEndsAfterTheConnectionClosedIsCounted(t *testing.T) {
	claude := &answering{
		usage: []string{`{"session":{"model_usage":{"claude-opus-5-5":{"inputTokens":1000}}}}`}, late: true,
		result: `{"type":"result","subtype":"success","modelUsage":{"claude-opus-5-5":{"inputTokens":1200,"costUSD":1}}}`,
	}
	_, used, _ := heard(t, claude, domain.Choice{})
	if len(used) != 1 || used["claude-opus-5-5"] != (domain.Tokens{In: 200}) {
		t.Errorf("it counted %v", used)
	}
}

func TestAnOlderTotalCountsNothingTwice(t *testing.T) {
	// The answer after a turn can have been worked out before the turn ended.
	claude := &answering{
		usage: []string{
			`{"session":{"model_usage":{"claude-opus-5-5":{"inputTokens":1000}}}}`,
			`{"session":{"model_usage":{"claude-opus-5-5":{"inputTokens":1200}}}}`,
		},
		result: `{"type":"result","subtype":"success","modelUsage":{"claude-opus-5-5":{"inputTokens":1500}}}`,
	}
	_, used, _ := heard(t, claude, domain.Choice{}, "hi", "again")
	if used["claude-opus-5-5"] != (domain.Tokens{In: 500}) {
		t.Errorf("it counted %v", used)
	}
}

func TestNothingIsCountedBeforeTheFirstAnswer(t *testing.T) {
	// Without the counts from before the first message, a total may be all of an earlier run's.
	claude := &answering{usage: []string{`{}`}, result: `{"type":"result","subtype":"success","modelUsage":{"claude-opus-5-5":{"inputTokens":1500}}}`}
	if _, used, _ := heard(t, claude, domain.Choice{}); len(used) != 0 {
		t.Errorf("it counted %v", used)
	}
}

func TestAChosenModelIsSetBeforeTheNextMessage(t *testing.T) {
	claude := &answering{usage: []string{`{}`}}
	took, _, _ := heard(t, claude, domain.Choice{Model: "haiku", Effort: "high"})
	want := []string{"initialize", "list_models", "get_usage", "get_settings", "get_context_usage", "set_model haiku", "apply_flag_settings", "get_settings", "message"}
	if len(claude.sent) < len(want) || !slices.Equal(claude.sent[:len(want)], want) {
		t.Errorf("it was sent %v", claude.sent)
	}
	if took != 1 {
		t.Errorf("it took %d messages of one", took)
	}
}
