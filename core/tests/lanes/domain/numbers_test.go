package domain_test

import (
	"testing"
	"time"

	"github.com/apourman/qbs/core/lanes/domain"
)

func TestCountsOfADayEndWithIt(t *testing.T) {
	monday := time.Date(2027, 1, 4, 23, 59, 0, 0, time.Local)
	var counts domain.Counts
	counts.Add(monday, domain.Spent{"a": {In: 1}})
	counts.Add(monday, domain.Spent{"a": {In: 2, Out: 3}})
	if got := counts.On(monday)["a"]; got != (domain.Tokens{In: 3, Out: 3}) {
		t.Errorf("on the day it has %v", got)
	}
	tuesday := monday.Add(time.Hour)
	if got := counts.On(tuesday); len(got) != 0 {
		t.Errorf("the next day it shows %v of the day before", got)
	}
	counts.Add(tuesday, domain.Spent{"a": {In: 5}})
	if got := counts.On(tuesday)["a"]; got != (domain.Tokens{In: 5}) {
		t.Errorf("the next day it has %v", got)
	}
}

func TestOnlyWhatTheAgentOfferedCanBeChosen(t *testing.T) {
	offers := []domain.Offer{{Value: "sonnet", Model: "claude-sonnet-5-5", Efforts: []string{"low", "high"}}, {Value: "haiku", Model: "claude-haiku-5-5"}}
	on := "claude-sonnet-5-5"
	for choice, refused := range map[domain.Choice]bool{
		{}: false, {Model: "haiku"}: false, {Effort: "high"}: false, {Model: "sonnet", Effort: "low"}: false,
		{Model: "gpt"}: true, {Model: "haiku", Effort: "low"}: true, {Effort: "max"}: true,
	} {
		if got := choice.Refusal(offers, on); (got != "") != refused {
			t.Errorf("%+v: %q", choice, got)
		}
	}
	running := domain.Running{Model: on, Effort: "low"}
	for choice, next := range map[domain.Choice]domain.Choice{
		{}: {}, {Model: "sonnet", Effort: "low"}: {}, {Model: "haiku"}: {Model: "claude-haiku-5-5"},
		{Effort: "high"}: {Effort: "high"}, {Model: "haiku", Effort: "high"}: {Model: "claude-haiku-5-5"},
	} {
		if got := choice.Next(offers, running); got != next {
			t.Errorf("%+v holds %+v from the next answer, not %+v", choice, got, next)
		}
	}
}

func TestALimitPastItsResetIsNotKnown(t *testing.T) {
	now := time.Date(2027, 1, 4, 12, 0, 0, 0, time.Local)
	for resets, lapsed := range map[time.Time]bool{{}: false, now.Add(time.Hour): false, now.Add(-time.Hour): true} {
		if got := (domain.Limit{Resets: resets}).Lapsed(now); got != lapsed {
			t.Errorf("one that resets at %s: %v", resets, got)
		}
	}
}
