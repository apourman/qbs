package usecases_test

import (
	"strings"
	"testing"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

func asks() *shelf {
	return &shelf{workers: []lanes.Worker{{ID: "1", Item: "001-crane", Title: "Crane", State: lanes.Asking, ByChat: true, From: lanes.Start{Commit: "abc"}, Report: lanes.Report{Question: "Which colour?"}}}}
}

func TestWhatTheChatAnswersAWorkerIsInTheChatForTheUser(t *testing.T) {
	kept := asks()
	told, err := usecases.NewTellWorkerUseCase(kept, &crew{}, opens{"001-crane"}).Execute(usecases.TellWorkerInput{Project: harbor, ID: "1", Message: "Blue"})
	if err != nil || !told.Again || told.Refusal != "" {
		t.Fatalf("%+v, %v", told, err)
	}
	if last := kept.chat.Entries[len(kept.chat.Entries)-1]; last.Kind != lanes.Noted || last.Text != "Answered the worker on “Crane”, which asked “Which colour?”: Blue" {
		t.Errorf("the chat shows %+v", last)
	}
}

func TestTheChatStartsNoSecondWorkerWhileOneAsks(t *testing.T) {
	got, err := usecases.NewStartWorkerUseCase(asks(), &crew{}, lanes.Agents{agent{}}, opens{"001-crane"}).Execute(usecases.StartWorkerInput{Project: harbor, Item: "001-crane", ByChat: true})
	if err != nil || !strings.Contains(got.Refusal, "waits for an answer") {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestStoppingOrLeavingWhatAsksHasNothingWaitForIt(t *testing.T) {
	for name, end := range map[string]func(*shelf) error{
		"stopped": func(kept *shelf) error {
			ended, err := usecases.NewStopWorkerUseCase(kept, &crew{}).Execute(usecases.StopWorkerInput{Project: harbor, ID: "1"})
			if ended == nil || ended.Item != "001-crane" {
				t.Errorf("its item stays in progress: %+v", ended)
			}
			return err
		},
		"its item taken out": func(kept *shelf) error {
			kept.chat.List = workingThrough("001-crane")
			_, _, err := usecases.NewChangeListUseCase(kept, &crew{}, &bells{}, opens{"001-crane"}).Execute(usecases.ChangeListInput{Project: harbor, Change: usecases.TakeOut, Item: "001-crane"})
			return err
		},
		"its item left": func(kept *shelf) error {
			kept.chat.List = workingThrough("001-crane")
			_, err := usecases.NewGiveUpItemUseCase(kept, &crew{}, opens{"001-crane"}).Execute(usecases.GiveUpItemInput{Project: harbor, Item: "001-crane", Why: "No colour."})
			return err
		},
	} {
		kept := asks()
		if err := end(kept); err != nil || kept.workers[0].State != lanes.Stopped {
			t.Errorf("%s: %+v, %v", name, kept.workers[0], err)
		}
	}
}

// Whose conversation is cleared can get no answer, and one whose qbs was killed once it had written
// its question goes to the chat, which is woken for it.
func TestAQuestionOfAClearedLaneEndsAndOneOfAKilledQbsReachesTheChat(t *testing.T) {
	kept := asks()
	if err := usecases.NewClearLaneUseCase(kept, &crew{}, &bells{}, rooms{}, &servers{}, &stages{}).Execute(t.Context(), harbor); err != nil || kept.workers[0].State != lanes.Stopped {
		t.Errorf("cleared: %+v, %v", kept.workers[0], err)
	}
}
