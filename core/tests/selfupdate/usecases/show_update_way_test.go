package usecases_test

import (
	"testing"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	app "github.com/apourman/qbs/core/selfupdate/usecases"
)

func TestShowUpdateWayOffersTheButtonOnlyWhereQbsCanReplaceItself(t *testing.T) {
	for name, c := range map[string]struct {
		qbs     installed
		running string
		want    selfupdate.Way
	}{
		"a release":                 {installed{os: "linux"}, "1.2.3", selfupdate.ByButton},
		"macOS":                     {installed{os: "darwin"}, "1.2.3", selfupdate.ByButton},
		"in a folder of root's":     {installed{os: "linux", locked: true}, "1.2.3", selfupdate.WithSudo},
		"run with sudo":             {installed{os: "linux", bySudo: true}, "1.2.3", selfupdate.WithSudo},
		"Windows":                   {installed{os: "windows"}, "1.2.3", selfupdate.ByButton},
		"Windows, not writable":     {installed{os: "windows", locked: true}, "1.2.3", selfupdate.ByHand},
		"Windows, from source":      {installed{os: "windows"}, "dev", selfupdate.ByHand},
		"from source":               {installed{os: "linux"}, "dev", selfupdate.ByHand},
		"from source, not writable": {installed{os: "linux", locked: true}, "dev", selfupdate.ByHand},
	} {
		if got := app.NewShowUpdateWayUseCase(&c.qbs, c.running).Execute(); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
