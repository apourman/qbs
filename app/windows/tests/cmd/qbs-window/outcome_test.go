//go:build windows

package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Every click ends in a working page, or in a sentence that says what is wrong.

// The stand-in takes its time when its folder holds "slow", and does not start when it holds
// "fails", saying what that file says. When it holds "hangs", one start says nothing until
// "late" appears, and then what that file says.
func init() {
	folder := os.Getenv("QBS_STAND_IN")
	if folder == "" {
		return
	}
	if _, err := os.Stat(filepath.Join(folder, "slow")); err == nil {
		time.Sleep(8 * time.Second)
	}
	if said, err := os.ReadFile(filepath.Join(folder, "fails")); err == nil {
		fmt.Fprintln(os.Stderr, string(said))
		os.Exit(1)
	}
	if os.Rename(filepath.Join(folder, "hangs"), filepath.Join(folder, "hung")) == nil {
		for range 1200 {
			if line, err := os.ReadFile(filepath.Join(folder, "late")); err == nil {
				fmt.Println(string(line))
				break
			}
			if _, err := os.Stat(filepath.Join(folder, "stop")); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		os.Exit(0)
	}
}

func TestASecondStartShowsTheQbsThatRunsNow(t *testing.T) {
	m := newMachine(t)
	m.start()
	m.shows("dark=")

	// The same qbs: it is asked, and the page is not opened again.
	m.answer("1", m.page.URL+"/?ticket=2", "")
	ends(t, m.start())
	within(t, 20*time.Second, "qbs to be asked again", func() bool { return len(m.asked()) == 2 })
	time.Sleep(2 * time.Second)
	if told := m.told(); len(told) != 2 {
		t.Errorf("the page of the same qbs was opened again: %q", told)
	}

	// A qbs that was updated, and moved as it was.
	m.place.Program = "/opt/moved/qbs"
	m.answer("2", m.page.URL+"/?ticket=3", "")
	ends(t, m.start())
	within(t, 30*time.Second, "the page of the new qbs", func() bool { return slices.Contains(m.told(), "GET /?ticket=3") })
	if asked := m.asked(); !slices.Contains(asked, m.question()) {
		t.Errorf("the qbs that moved was not asked: %q", asked)
	}
}

func TestAFailureIsShownAndTheNextStartTriesAgain(t *testing.T) {
	atEachPlace(t, showsAFailureAndTriesAgain)
}

func showsAFailureAndTriesAgain(m *machine) {
	t := m.T
	fails := filepath.Join(m.folder, "fails")
	if err := os.WriteFile(fails, []byte("qbs: the stand-in cannot start"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.start()
	m.says("qbs: the stand-in cannot start")

	if err := os.Remove(fails); err != nil {
		t.Fatal(err)
	}
	ends(t, m.start())
	m.shows("dark=")
}

func TestAProblemIsShownInPlaceOfThePage(t *testing.T) {
	const problem = "Set networkingMode=mirrored in .wslconfig."
	m := newMachine(t)
	m.answer("1", m.page.URL+"/?ticket=1", problem)
	m.start()
	m.says(problem)
	if told := m.told(); len(told) != 0 {
		t.Errorf("the address was opened all the same: %q", told)
	}

	// Once it is gone, the same qbs's page takes the sentence's place.
	m.answer("1", m.page.URL+"/?ticket=2", "")
	ends(t, m.start())
	m.shows("dark=")
	if told := m.told(); told[0] != "GET /?ticket=2" {
		t.Errorf("got %q", told)
	}

	// And a sentence takes a page's place.
	m.answer("1", m.page.URL+"/?ticket=3", problem)
	ends(t, m.start())
	m.says(problem)
}

func TestItSaysThatItWaitsForASlowQbs(t *testing.T) {
	m := newMachine(t)
	if err := os.WriteFile(filepath.Join(m.folder, "slow"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.start()
	m.says("Waiting for qbs in Stand-in")
	m.shows("dark=")
}

func TestAStartThatHangsIsAskedAgain(t *testing.T) {
	m := newMachine(t)
	if err := os.WriteFile(filepath.Join(m.folder, "hangs"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.start()
	m.says("Click the qbs icon again to try anew")

	m.answer("2", m.page.URL+"/?ticket=2", "")
	ends(t, m.start())
	m.shows("dark=")

	// The start that hung answers at last, with what is old by now.
	line, _ := json.Marshal(map[string]any{"contract": 1, "address": m.page.URL + "/?ticket=1", "started": "1"})
	late := filepath.Join(m.folder, "late")
	if err := os.WriteFile(late+".part", line, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(late+".part", late); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	if told := m.told(); len(told) != 2 || told[0] != "GET /?ticket=2" {
		t.Errorf("got %q", told)
	}
}

func TestAPageThatFailedToLoadIsOpenedAtTheNextStart(t *testing.T) {
	m := newMachine(t)
	nobody := httptest.NewServer(http.NotFoundHandler())
	nobody.Close()
	m.answer("1", nobody.URL+"/?ticket=1", "")
	m.start()
	m.says("ERR_CONNECTION_REFUSED")

	m.answer("1", m.page.URL+"/?ticket=2", "") // the same qbs
	ends(t, m.start())
	m.shows("dark=")
}

func TestAStartWhileThePageLoadsLeavesItToLoad(t *testing.T) {
	m := newMachine(t)
	m.slow = 5 * time.Second
	m.start()
	m.shows("GET /?ticket=1")
	m.answer("1", m.page.URL+"/?ticket=2", "") // the same qbs
	ends(t, m.start())
	m.shows("dark=")
	time.Sleep(time.Second)
	if asked, told := len(m.asked()), m.told(); asked != 2 || len(told) != 2 {
		t.Errorf("asked %d times, got %q", asked, told)
	}
}

// asked returns the command line of each time the stand-in was asked and answered.
func (m *machine) asked() (lines []string) {
	files, _ := filepath.Glob(filepath.Join(m.folder, "asked-*"))
	for _, file := range files {
		line, _ := os.ReadFile(file)
		lines = append(lines, string(line))
	}
	return lines
}

// says waits until the window shows a sentence that holds what, as a screen reader reads it.
func (m *machine) says(what string) {
	m.Helper()
	var read string
	for until := time.Now().Add(time.Minute); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
		shown := m.windows()
		if len(shown) != 1 {
			continue
		}
		script := fmt.Sprintf(`Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$window = [Windows.Automation.AutomationElement]::FromHandle([IntPtr]%d)
foreach ($one in $window.FindAll('Descendants', [Windows.Automation.Condition]::TrueCondition)) { $one.Current.Name }`, shown[0])
		out, _ := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script).Output()
		if read = string(out); strings.Contains(read, what) {
			return
		}
	}
	m.Fatalf("the window does not say %q; it reads %q", what, read)
}
