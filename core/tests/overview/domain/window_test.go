package domain_test

import (
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
)

func TestOnlyAReleaseHasAWindow(t *testing.T) {
	for version, want := range map[string]string{
		"1.20.3":                               "qbs-window_1.20.3_windows_arm64.exe",
		"dev":                                  "",
		"0.74.1-0.20261228101530-d6f3c32aaaaa": "", // go install of a commit
		"0.74.0+dirty":                         "",
		"../1.2.3":                             "",
	} {
		if file, err := overview.WindowFile(version, "arm64"); file != want || (err == nil) != (want != "") {
			t.Errorf("WindowFile(%q) = %q, %v; want %q", version, file, err, want)
		}
	}
}

func TestAWindowIsBehindWhenItIsOlderOrQbsKeptNoTrackOfIt(t *testing.T) {
	for name, c := range map[string]struct {
		window overview.Window
		qbs    string
		behind bool
	}{
		"the same":                   {overview.Window{Installed: true, Version: "1.9.0"}, "1.9.0", false},
		"older":                      {overview.Window{Installed: true, Version: "1.9.0"}, "1.10.0", true},
		"newer, as another Ubuntu's": {overview.Window{Installed: true, Version: "1.10.0"}, "1.9.0", false},
		"older in the first number":  {overview.Window{Installed: true, Version: "1.9.9"}, "2.0.0", true},
		"no note":                    {overview.Window{Installed: true}, "1.9.0", true},
		"a note that says nonsense":  {overview.Window{Installed: true, Version: "newest"}, "1.9.0", true},
		"not there":                  {overview.Window{}, "1.9.0", false},
		"qbs built from source":      {overview.Window{Installed: true}, "dev", false},
	} {
		if got := c.window.Behind(c.qbs); got != c.behind {
			t.Errorf("%s: behind = %v, want %v", name, got, c.behind)
		}
	}
}
