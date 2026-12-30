package usecases_test

import (
	"cmp"
	"errors"
	"reflect"
	"testing"
	"time"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	app "github.com/apourman/qbs/core/selfupdate/usecases"
)

func TestShowCheckOffersTheReleaseUntilItRuns(t *testing.T) {
	check := selfupdate.Check{At: time.Now(), Latest: "0.76.0", News: []string{"One."}}
	for name, c := range map[string]struct {
		checks  kept
		running string
		now     string // the installed version, or "" for the one that runs
		want    app.ShownCheck
	}{
		"newer":              {kept{check: check}, "0.75.0", "", app.ShownCheck{Check: check, Newer: true}},
		"it runs":            {kept{check: check}, "0.76.0", "", app.ShownCheck{Check: check}},
		"installed already":  {kept{check: check}, "0.75.0", "0.76.0", app.ShownCheck{Check: check}},
		"a later one is in":  {kept{check: check}, "0.75.0", "0.77.0", app.ShownCheck{Check: check}},
		"an older one is in": {kept{check: check}, "0.74.0", "0.75.0", app.ShownCheck{Check: check, Newer: true}},
		"built from source":  {kept{check: check}, "dev", "", app.ShownCheck{Check: check}},
		"never checked":      {kept{}, "0.75.0", "", app.ShownCheck{}},
		"cannot be read":     {kept{check: check, err: errors.New("no")}, "0.75.0", "", app.ShownCheck{}},
		"holds no version":   {kept{check: selfupdate.Check{At: time.Now(), Latest: "x"}}, "0.75.0", "", app.ShownCheck{}},
	} {
		if got := app.NewShowCheckUseCase(&c.checks, &installed{version: cmp.Or(c.now, c.running)}, c.running).Execute(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
