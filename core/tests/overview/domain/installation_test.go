package domain_test

import (
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
)

func TestAnIconFromWSLNamesItsDistribution(t *testing.T) {
	const window = `C:\Users\me\AppData\Local\qbs\qbs-window.exe`
	for name, c := range map[string]struct {
		icon overview.Icon
		want string
	}{
		"the window of a qbs in WSL":  {overview.Icon{Target: window, Arguments: `Ubuntu "/usr/bin/qbs" "/home/me/code"`}, "Ubuntu"},
		"a browser window of one":     {overview.Icon{Target: `C:\Program Files\WSL\wslg.exe`, Arguments: `-d Ubuntu-24.04 --cd "~" --shell-type login -- "/usr/bin/qbs" "app"`}, "Ubuntu-24.04"},
		"the window beside qbs":       {overview.Icon{Target: window, Arguments: `"C:\my code"`}, ""},
		"a browser window of qbs.exe": {overview.Icon{Target: `C:\qbs\qbs.exe`, Arguments: `"app" "--from-icon" "C:\code"`}, ""},
		"another program":             {overview.Icon{Target: `C:\other.exe`, Arguments: `-d Ubuntu`}, ""},
		"no icon":                     {overview.Icon{}, ""},
	} {
		if got := c.icon.Distribution(); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if got, want := c.icon.OpensWindows(), name == "the window beside qbs" || name == "a browser window of qbs.exe"; got != want {
			t.Errorf("%s: opens a qbs on Windows: %v, want %v", name, got, want)
		}
	}
}

func TestAnIconStartsOnlyWhatIsInItsFolder(t *testing.T) {
	icon := overview.Icon{Target: `C:\Users\Me\Programs\qbs\qbs-window.exe`}
	for folder, want := range map[string]bool{`c:\users\me\programs\qbs`: true, `C:\Users\Me\Programs\qb`: false, `C:\Users\Me\qbs`: false} {
		if got := icon.Starts(folder); got != want {
			t.Errorf("%s: %v", folder, got)
		}
	}
}

// Taking away what was added gives the PATH from before, byte for byte.
func TestThePathIsAsItWasOnceTheFolderIsGone(t *testing.T) {
	const folder = `C:\Users\me\Programs\qbs`
	for before, with := range map[string]string{
		"":                                folder,
		`C:\a`:                            `C:\a;` + folder,
		`C:\a;`:                           `C:\a;` + folder + `;`,
		`%USERPROFILE%\bin;;C:\b c`:       `%USERPROFILE%\bin;;C:\b c;` + folder,
		`C:\Users\Me\Programs\qbs\other;`: `C:\Users\Me\Programs\qbs\other;` + folder + `;`,
	} {
		added := overview.SearchPath(before).With(folder)
		if string(added) != with || added.With(folder) != added || !added.Has(`c:\users\ME\programs\qbs\`) {
			t.Errorf("%q with the folder = %q, want %q once", before, added, with)
		}
		if removed := added.Without(folder); string(removed) != before {
			t.Errorf("%q without the folder = %q, want %q", added, removed, before)
		}
	}
}
