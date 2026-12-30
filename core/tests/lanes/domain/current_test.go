package domain_test

import (
	"strings"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

func TestALaneShowsWhatMattersNow(t *testing.T) {
	now := time.Now()
	ended := func(id string, ago time.Duration) lanes.Worker {
		return lanes.Worker{ID: id, State: lanes.Finished, Started: now.Add(-ago - time.Minute), Ended: now.Add(-ago)}
	}
	waits := ended("2", 1000*time.Hour)
	waits.Made, waits.Report.Left = "abc", []string{"Windows"}
	older, newer := ended("3", time.Hour), ended("4", time.Hour)
	older.Item, newer.Item = "001-crane", "001-crane"
	lost := lanes.Worker{ID: "9", State: lanes.Failed, Started: now.Add(-time.Hour)} // qbs was closed under it
	var ids []string
	for _, w := range lanes.Current([]lanes.Worker{
		{ID: "0", State: lanes.Working, Started: now.Add(-1000 * time.Hour)}, ended("1", 1000*time.Hour), waits, older, newer, ended("5", time.Hour), lost, {ID: "10", State: lanes.Working, Started: now},
	}, now) {
		ids = append(ids, w.ID)
	}
	if got := strings.Join(ids, " "); got != "10 0 2 9 5 4" {
		t.Errorf("it shows %s", got)
	}
}
