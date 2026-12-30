package usecases_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
)

// program is the file of qbs, which says it is version, or fails when that is "".
type program struct {
	built   time.Time
	version string
}

func (p program) Built() time.Time { return p.built }
func (p program) Version() (string, error) {
	if p.version == "" {
		return "", errors.New("it does not start")
	}
	return p.version, nil
}

func TestShowVersionNamesAFileThatChangedSinceTheStart(t *testing.T) {
	started := overview.Running{Started: noon}
	succeeds := []string{"updated"}
	for name, c := range map[string]struct {
		program program
		version string
		want    overview.Version
	}{
		"nothing changed":           {program{noon.Add(-time.Hour), "0.75.0"}, "0.75.0", overview.Version{Running: "0.75.0", Released: true}},
		"updated":                   {program{noon.Add(time.Hour), "0.76.0"}, "0.75.0", overview.Version{Running: "0.75.0", Released: true, Installed: "0.76.0"}},
		"back to an older one":      {program{noon.Add(time.Hour), "0.74.0"}, "0.75.0", overview.Version{Running: "0.75.0", Released: true, Installed: "0.74.0"}},
		"replaced by a broken file": {program{noon.Add(time.Hour), ""}, "0.75.0", overview.Version{Running: "0.75.0", Released: true}},
		"the file is gone":          {program{}, "0.75.0", overview.Version{Running: "0.75.0", Released: true}},
		"built from source":         {program{noon.Add(-time.Hour), "dev"}, "dev", overview.Version{Running: "dev"}},
	} {
		got := app.NewShowVersionUseCase(c.program, c.version).Execute(started)
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
		if got.Succeeds() != slices.Contains(succeeds, name) {
			t.Errorf("%s: it takes the place of the running one: %v", name, got.Succeeds())
		}
	}
}
