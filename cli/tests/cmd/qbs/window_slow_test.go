package qbs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestASlowWindowsDoesNotHoldTheVersionBack(t *testing.T) {
	c := newComputer(t)
	standInWSL(t, "nat")
	standInWindows(t).ownWindow(t).put("an earlier window")
	bin := t.TempDir()
	answer := filepath.Join(bin, "answer")
	machine.Program(t, bin, "powershell.exe", "", `while [ ! -e '`+answer+`' ]; do sleep 0.1; done; printf 'C:\\Local\r\n'`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	serving, _, err := startQbs(program, c.Path("."), 1, "app", c.Path("."))
	if err != nil {
		t.Fatal(err)
	}
	serving.T = t
	defer serving.stop(t)
	// Windows answers once the test is over at the latest, so nothing is left waiting.
	release := func() {
		if err := os.WriteFile(answer, nil, 0o644); err != nil {
			t.Error(err)
		}
	}
	defer release()
	b := serving.Browser()
	serving.Get(b, serving.Opened)

	_, said, _ := serving.Get(b, "/api/versions")
	if !strings.Contains(said, `"version":"`+version+`"`) || !strings.Contains(said, `"window":null`) {
		t.Errorf("while Windows says nothing: %s", said)
	}
	release()
	if !machine.Until(func() bool {
		_, said, _ = serving.Get(b, "/api/versions")
		return strings.Contains(said, `"window":{"installed":true`)
	}) {
		t.Errorf("once Windows answered: %s", said)
	}
}
