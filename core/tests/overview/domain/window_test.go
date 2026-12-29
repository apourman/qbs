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
