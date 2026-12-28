package usecases_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	overview "github.com/apourman/qbs/qbs/overview/domain"
	app "github.com/apourman/qbs/qbs/overview/usecases"
)

// instances holds the apps that run, by port. Those in stuck do not stop.
type instances struct {
	running map[string]overview.Running
	built   time.Time
	stuck   []string
	stopped []string
}

func (i *instances) Find(port string) (overview.Running, bool) {
	running, ok := i.running[port]
	return running, ok
}
func (i *instances) Built() time.Time { return i.built }
func (i *instances) Stop(port string) error {
	i.stopped = append(i.stopped, port)
	if slices.Contains(i.stuck, port) {
		return errors.New("busy")
	}
	return nil
}

// records holds a port for each folder.
type records map[string]string

func (r records) Port(folder string) (string, bool) {
	port, ok := r[folder]
	return port, ok
}
func (r records) Save(folder, port string) error {
	r[folder] = port
	return nil
}
func (r records) Hold(string) func() { return func() {} }

var (
	noon    = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	current = overview.Running{Folder: "/repos", Started: noon.Add(time.Hour)}
	old     = overview.Running{Folder: "/repos", Started: noon.Add(-time.Hour)}
	other   = overview.Running{Folder: "/other", Started: noon.Add(time.Hour)}
)

type running = map[string]overview.Running

func TestFindAppReusesOnlyTheSameUpToDateApp(t *testing.T) {
	const usual = "4318"
	for name, c := range map[string]struct {
		running  running
		recorded string
		stuck    []string
		port     string
		stopped  []string
	}{
		"nothing runs":               {},
		"the same folder":            {running: running{usual: current}, port: usual},
		"another folder":             {running: running{usual: other}},
		"qbs was updated since":      {running: running{usual: old}, stopped: []string{usual}},
		"an old one won't leave":     {running: running{usual: old}, stuck: []string{usual}, port: usual, stopped: []string{usual}},
		"it is recorded":             {running: running{usual: other, "50000": current}, recorded: "50000", port: "50000"},
		"the record comes first":     {running: running{usual: old, "50000": current}, recorded: "50000", port: "50000"},
		"nothing at the record":      {running: running{usual: current}, recorded: "50000", port: usual},
		"another folder at it":       {running: running{"50000": other}, recorded: "50000"},
		"an old one at the record":   {running: running{"50000": old}, recorded: "50000", stopped: []string{"50000"}},
		"old ones everywhere":        {running: running{usual: old, "50000": old}, recorded: "50000", stopped: []string{"50000", usual}},
		"the usual port is recorded": {running: running{usual: old}, recorded: usual, stopped: []string{usual}},
	} {
		i, r := &instances{running: c.running, built: noon, stuck: c.stuck}, records{}
		if c.recorded != "" {
			r["/repos"] = c.recorded
		}
		port, ok := app.NewFindAppUseCase(i, r, usual).Execute("/repos")
		if port != c.port || ok != (c.port != "") || !slices.Equal(i.stopped, c.stopped) {
			t.Errorf("%s: found %q, %v and stopped %v, want %q and %v", name, port, ok, i.stopped, c.port, c.stopped)
		}
	}
}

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
		err := app.NewRecordAppUseCase(&instances{running: c.running, built: noon}, r).Execute("/repos", "1")
		if err != nil || r["/repos"] != c.want {
			t.Errorf("%s: recorded %q, %v, want %q", name, r["/repos"], err, c.want)
		}
	}
}
