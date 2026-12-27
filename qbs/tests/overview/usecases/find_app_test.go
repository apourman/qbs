package usecases_test

import (
	"errors"
	"testing"
	"time"

	overview "github.com/apourman/qbs/qbs/overview/domain"
	app "github.com/apourman/qbs/qbs/overview/usecases"
)

type instance struct {
	running overview.Running
	found   bool
	built   time.Time
	stuck   error
	stops   int
}

func (i *instance) Find() (overview.Running, bool) { return i.running, i.found }
func (i *instance) Built() time.Time               { return i.built }
func (i *instance) Stop() error {
	i.stops++
	return i.stuck
}

func TestFindAppReusesOnlyTheSameUpToDateApp(t *testing.T) {
	noon := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		i     instance
		found bool
		stops int
	}{
		"nothing runs":           {instance{}, false, 0},
		"the same folder":        {instance{running: overview.Running{Folder: "/repos", Started: noon}, found: true, built: noon.Add(-time.Hour)}, true, 0},
		"another folder":         {instance{running: overview.Running{Folder: "/other", Started: noon}, found: true}, false, 0},
		"qbs was updated since":  {instance{running: overview.Running{Folder: "/repos", Started: noon}, found: true, built: noon.Add(time.Hour)}, false, 1},
		"an old one won't leave": {instance{running: overview.Running{Folder: "/repos", Started: noon}, found: true, built: noon.Add(time.Hour), stuck: errors.New("busy")}, true, 1},
	} {
		if got := app.NewFindAppUseCase(&c.i).Execute("/repos"); got != c.found || c.i.stops != c.stops {
			t.Errorf("%s: found %v after %d stops, want %v after %d", name, got, c.i.stops, c.found, c.stops)
		}
	}
}
