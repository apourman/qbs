package usecases_test

import (
	"testing"

	app "github.com/apourman/qbs/core/overview/usecases"
)

func TestRecordAppKeepsANewerAppRecorded(t *testing.T) {
	for name, c := range map[string]struct {
		running  running
		recorded string
		want     string
	}{
		"none is recorded":      {nil, "", "1"},
		"the recorded one left": {nil, "2", "1"},
		"it still runs":         {running{"2": current}, "2", "2"},
		"it is an old one":      {running{"2": old}, "2", "1"},
		"it has another folder": {running{"2": other}, "2", "1"},
	} {
		r := records{}
		if c.recorded != "" {
			r["/repos"] = c.recorded
		}
		err := app.NewRecordAppUseCase(&instances{running: c.running, built: noon}, r).Execute(app.RecordAppInput{Folder: "/repos", Port: "1"})
		if err != nil || r["/repos"] != c.want {
			t.Errorf("%s: recorded %q, %v, want %q", name, r["/repos"], err, c.want)
		}
	}
}
