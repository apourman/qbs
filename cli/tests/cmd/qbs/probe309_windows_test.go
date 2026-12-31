package qbs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/shared/data"
)

// Temporary, for Backlog 309. The text that every scanner takes for a virus, which harms nothing.
var eicar = strings.Join([]string{`X5O!P%@AP[4\PZX54(P^)7CC)7}$`, `EICAR-STANDARD-ANTIVIRUS`, `-TEST-FILE!$H+H*`}, "")

func TestProbeAnUpdateThatDefenderRefuses(t *testing.T) {
	c := newComputer(t)
	newSynced(t, c.Path("."))
	qbs := install(t, version)
	publish(t, newest, []byte(eicar))
	for range 3 {
		said, err := qbs.run("update")
		t.Logf("qbs update says %q, %v", said, err)
		if err == nil || !strings.Contains(said, "Windows took the new qbs for a virus. The earlier version is still there and works. Try again later.") {
			t.Error("not in those words")
		}
		qbs.is(version)
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(qbs.path), "*"))
	t.Logf("beside it: %q", files)
}

func TestProbeAProgramThatDefenderRefusesInItsPlace(t *testing.T) {
	c := newComputer(t)
	newSynced(t, c.Path("."))
	qbs := install(t, version)
	err := data.PutProgram([]byte(eicar), qbs.path, 0o755, func(file string) error {
		if file != qbs.path {
			return nil // as when Windows finds it only later
		}
		_, err := data.VersionOf(file)
		return err
	})
	t.Logf("PutProgram: %v", err)
	if err == nil || err.Error() != "Windows took it for a virus" {
		t.Error("not in those words")
	}
	qbs.is(version)

	// And once more, long after the update, with the earlier one beside it.
	old := filepath.Join(filepath.Dir(qbs.path), "qbs-1.old")
	if err := os.Rename(qbs.path, old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(qbs.path, []byte(eicar), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = data.VersionOf(qbs.path)
	t.Logf("starting it: %v", err)
	t.Logf("PutBack: %v", data.PutBack(qbs.path))
	qbs.is(version)
}
