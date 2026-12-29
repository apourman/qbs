package usecases_test

import (
	"testing"

	app "github.com/apourman/qbs/core/overview/usecases"
)

func TestFindCurrentAppSkipsAnOlderOneAndStopsNone(t *testing.T) {
	const usual = "4318"
	for name, c := range map[string]struct {
		running  running
		recorded string
		port     string
	}{
		"nothing runs":          {},
		"the same folder":       {running: running{usual: current}, port: usual},
		"another folder":        {running: running{usual: other}},
		"an older one":          {running: running{usual: old}},
		"it is recorded":        {running: running{usual: other, "50000": current}, recorded: "50000", port: "50000"},
		"nothing at the record": {running: running{usual: current}, recorded: "50000", port: usual},
		"an older one recorded": {running: running{usual: current, "50000": old}, recorded: "50000", port: usual},
		"older ones everywhere": {running: running{usual: old, "50000": old}, recorded: "50000"},
	} {
		i, r := &instances{running: c.running, built: noon}, records{}
		if c.recorded != "" {
			r["/repos"] = c.recorded
		}
		port, started, ok := app.NewFindCurrentAppUseCase(i, r, usual).Execute("/repos")
		if port != c.port || ok != (c.port != "") || started != c.running[c.port].Started || len(i.stopped) > 0 {
			t.Errorf("%s: found %q, %v and stopped %v, want %q", name, port, ok, i.stopped, c.port)
		}
	}
}
