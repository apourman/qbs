package qbs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// Someone switches the computer off in the middle, or ends qbs.
func TestAnUpdateThatIsCutOffLeavesAQbsThatStartsAndASecondFinishesIt(t *testing.T) {
	for moment, m := range map[string]struct {
		held string // the file that is on its way
		slow bool   // or whether the new qbs is being tried
		left string // the version that is there afterwards
	}{
		"qbs is on its way":        {held: qbsFile, left: version},
		"the new qbs is tried":     {slow: true, left: version},
		"its window is on its way": {held: windowFile, left: newest},
	} {
		t.Run(moment, func(t *testing.T) {
			c := newComputer(t)
			qbs := install(t, version)
			own := qbs.window(t)
			own.put("an earlier window")
			s := newSynced(t, c.Path("."))
			s.sync("")
			tried := filepath.Join(t.TempDir(), "tried")
			var release *machine.Release
			if m.slow {
				release = publish(t, newest, machine.Carrying(t, "#!/bin/sh\necho ${QBS_TEST_PID:-$$} >'"+filepath.ToSlash(tried)+"'\nsleep 4\necho qbs "+newest+"\n"))
			} else {
				release = publishNewest(t)
				holdWindow(release, newest)
			}
			sent := watch(release, m.held)

			cmd := exec.Command(qbs.path, "update")
			cmd.Env = environment()
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			trying := 0
			if !machine.Until(func() bool {
				if m.slow {
					id, _ := os.ReadFile(tried)
					trying, _ = strconv.Atoi(strings.TrimSpace(string(id)))
					return trying > 0
				}
				return sent.count(m.held) > 0
			}) {
				t.Fatal("the update never came so far")
			}
			killAll(cmd)
			_ = cmd.Wait()
			if !m.slow {
				sent.next <- struct{}{}
			}

			qbs.is(m.left)
			own.holds("an earlier window")
			s.marked(false, wizards...)

			if m.slow {
				if !machine.Until(func() bool { return !machine.Running(trying) }) {
					t.Fatal("what it tried does not end")
				}
				release = publishNewest(t)
			}
			release.Sending = nil
			_, window := holdWindow(release, newest)
			if said, err := qbs.run("update"); err != nil {
				t.Errorf("the second time: %v: %s", err, said)
			}
			qbs.is(newest)
			own.holds(window)
			s.marked(true, append(wizards, others...)...)
		})
	}
}

// A new qbs can start while it is tried, and no more once it is in its place, as when a virus
// scanner takes it there.
func TestAnUpdateToAQbsThatStartsOnlyOnceLeavesTheEarlierOne(t *testing.T) {
	c := newComputer(t)
	newSynced(t, c.Path("."))
	qbs := install(t, version)
	tried := filepath.ToSlash(filepath.Join(t.TempDir(), "tried"))
	publish(t, newest, machine.Carrying(t, "#!/bin/sh\n[ ! -e '"+tried+"' ] || exit 1\n: >'"+tried+"'\necho qbs "+newest+"\n"))
	said, err := qbs.run("update")
	if err == nil || strings.Contains(said, "updated") || !strings.Contains(said, "the downloaded qbs does not start") {
		t.Errorf("it says %q, %v", said, err)
	}
	if _, err := os.Stat(tried); err != nil {
		t.Error("it was not tried:", err)
	}
	qbs.is(version)
}

// What an update could not clear away itself goes when qbs starts the next time.
func TestTheReplacedQbsGoesWhenQbsStartsAgain(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows keeps the file of a program that runs, so elsewhere none is left")
	}
	c := newComputer(t)
	newSynced(t, c.Path("."))
	publishNewest(t)
	qbs := install(t, version)
	left := func() []string {
		t.Helper()
		found, err := filepath.Glob(filepath.Join(filepath.Dir(qbs.path), "qbs-*"))
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	if said, err := qbs.run("update"); err != nil {
		t.Fatalf("%v: %s", err, said)
	}
	if found := left(); len(found) != 1 {
		t.Errorf("the update left %q, want the qbs that ran it", found)
	}
	qbs.is(newest) // which starts it
	if found := left(); len(found) != 0 {
		t.Errorf("still there: %q", found)
	}
}
