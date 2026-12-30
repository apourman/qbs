package usecases_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	app "github.com/apourman/qbs/core/selfupdate/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// kept is a Checks in memory. err is why it cannot be read or written.
type kept struct {
	check selfupdate.Check
	err   error
}

func (k *kept) Kept() (selfupdate.Check, error) { return k.check, k.err }

func (k *kept) Keep(check selfupdate.Check) error {
	if k.err == nil {
		k.check = check
	}
	return k.err
}

func TestCheckForUpdatesKeepsTheLastAnswerWhenThereIsNone(t *testing.T) {
	last := selfupdate.Check{At: time.Now().AddDate(0, 0, -3), Latest: "0.76.0", News: []string{"One."}}
	for name, c := range map[string]struct {
		github published
		says   string // of the refusal, or "" for an answer
	}{
		"an answer":       {published{latest: "v0.77.0", notes: "## What's new\n- Two.\n"}, ""},
		"offline":         {published{err: shared.Unreachable{Err: errors.New("no such host")}}, "could not reach GitHub"},
		"turned away":     {published{err: shared.TurnedAway("403 Forbidden")}, "turned qbs away"},
		"nonsense":        {published{err: errors.New("invalid character")}, "could not read"},
		"no version":      {published{latest: "nightly"}, "could not read"},
		"a version and …": {published{latest: `v0.77.0"><script>`}, "could not read"},
	} {
		checks := &kept{check: last}
		refusal, err := app.NewCheckForUpdatesUseCase(c.github, checks).Execute()
		if err != nil || (refusal == "") != (c.says == "") || !strings.Contains(refusal, c.says) {
			t.Errorf("%s: %q, %v", name, refusal, err)
		}
		if c.says != "" {
			if !reflect.DeepEqual(checks.check, last) {
				t.Errorf("%s: the last answer became %+v", name, checks.check)
			}
			continue
		}
		if got := checks.check; got.Latest != "0.77.0" || !reflect.DeepEqual(got.News, []string{"Two."}) || time.Since(got.At) > time.Minute {
			t.Errorf("%s: it kept %+v", name, got)
		}
	}
	if _, err := app.NewCheckForUpdatesUseCase(published{latest: "v0.77.0"}, &kept{err: errors.New("disk full")}).Execute(); err == nil {
		t.Error("an answer that could not be kept is no error")
	}
}

func TestShowCheckOffersTheReleaseUntilItRuns(t *testing.T) {
	check := selfupdate.Check{At: time.Now(), Latest: "0.76.0", News: []string{"One."}}
	for name, c := range map[string]struct {
		checks  kept
		running string
		want    app.ShownCheck
	}{
		"newer":             {kept{check: check}, "0.75.0", app.ShownCheck{Check: check, Newer: true}},
		"it runs":           {kept{check: check}, "0.76.0", app.ShownCheck{Check: check}},
		"built from source": {kept{check: check}, "dev", app.ShownCheck{Check: check}},
		"never checked":     {kept{}, "0.75.0", app.ShownCheck{}},
		"cannot be read":    {kept{check: check, err: errors.New("no")}, "0.75.0", app.ShownCheck{}},
		"holds no version":  {kept{check: selfupdate.Check{At: time.Now(), Latest: "x"}}, "0.75.0", app.ShownCheck{}},
	} {
		if got := app.NewShowCheckUseCase(&c.checks, c.running).Execute(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
