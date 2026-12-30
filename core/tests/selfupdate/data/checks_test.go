package data_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/apourman/qbs/core/selfupdate/data"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
)

func TestChecksKeepTheLastOne(t *testing.T) {
	checks := data.Checks{Path: filepath.Join(t.TempDir(), "qbs", "update-check.json")}
	if check, err := checks.Kept(); err != nil || !reflect.DeepEqual(check, selfupdate.Check{}) {
		t.Errorf("before the first: %+v, %v", check, err)
	}
	for _, want := range []selfupdate.Check{
		{At: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC), Latest: "0.76.0", News: []string{"One.", "<b>Two</b>."}},
		{At: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), Latest: "0.77.0"},
	} {
		if err := checks.Keep(want); err != nil {
			t.Fatal(err)
		}
		if check, err := checks.Kept(); err != nil || !reflect.DeepEqual(check, want) {
			t.Errorf("it kept %+v, %v, want %+v", check, err, want)
		}
	}
	if err := os.WriteFile(checks.Path, []byte(`{"at":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if check, err := checks.Kept(); err == nil {
		t.Errorf("a broken file is %+v", check)
	}
}
