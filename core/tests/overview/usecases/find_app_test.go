package usecases_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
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
	busy    = overview.Running{Folder: "/repos", Started: noon.Add(-time.Hour), Updating: true}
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
		"it is at the update":        {running: running{usual: busy}, port: usual},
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
		port, started, ok := app.NewFindAppUseCase(i, r, usual).Execute("/repos")
		if port != c.port || ok != (c.port != "") || started != c.running[c.port].Started || !slices.Equal(i.stopped, c.stopped) {
			t.Errorf("%s: found %q, %v and stopped %v, want %q and %v", name, port, ok, i.stopped, c.port, c.stopped)
		}
	}
}
