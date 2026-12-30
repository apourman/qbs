package domain_test

import (
	"strings"
	"testing"

	"github.com/apourman/qbs/app/windows/page/domain"
)

func TestAPlaceNamesADistributionAndTwoAbsolutePaths(t *testing.T) {
	good := domain.Place{Distribution: "Ubuntu-24.04", Program: "/usr/bin/qbs", Folder: "/home/me/my code"}
	if why := good.Refusal(); why != "" {
		t.Errorf("a good place was refused: %s", why)
	}
	const needsDistribution = "name of a WSL distribution"
	for name, c := range map[string]struct {
		change func(*domain.Place)
		says   string // a part of the sentence
	}{
		"no distribution":             {func(p *domain.Place) { p.Distribution = "" }, needsDistribution},
		"an option for one":           {func(p *domain.Place) { p.Distribution = "--shutdown" }, needsDistribution},
		"a second word in one":        {func(p *domain.Place) { p.Distribution = "Ubuntu --shutdown" }, needsDistribution},
		"a quote in one":              {func(p *domain.Place) { p.Distribution = `Ubuntu"` }, needsDistribution},
		"a backslash in one":          {func(p *domain.Place) { p.Distribution = `Ubuntu\` }, needsDistribution},
		"a command in one":            {func(p *domain.Place) { p.Distribution = "Ubuntu;id" }, needsDistribution},
		"a variable in one":           {func(p *domain.Place) { p.Distribution = "$HOME" }, needsDistribution},
		"a distribution of two lines": {func(p *domain.Place) { p.Distribution = "Ubuntu\n" }, needsDistribution},
		"a program looked up by name": {func(p *domain.Place) { p.Program = "qbs" }, "path of qbs"},
		"a program of two lines":      {func(p *domain.Place) { p.Program = "/usr/bin\n/qbs" }, "line break"},
		"no folder":                   {func(p *domain.Place) { p.Folder = "" }, "path of the folder"},
		"a folder of two lines":       {func(p *domain.Place) { p.Folder = "/home\n/me" }, "line break"},
	} {
		place := good
		c.change(&place)
		if why := place.Refusal(); !strings.Contains(why, c.says) {
			t.Errorf("%s: got %q", name, why)
		}
	}
}

func TestStartsForOneFolderShareAWindow(t *testing.T) {
	place := domain.Place{Distribution: "Ubuntu", Program: "/usr/bin/qbs", Folder: "/home/me"}
	moved, other := place, place
	moved.Program = "/opt/qbs"
	other.Folder = "/home/you"
	if place.ID() != moved.ID() || place.ID() == other.ID() {
		t.Errorf("got %s, %s for a qbs that moved and %s for another folder", place.ID(), moved.ID(), other.ID())
	}
}

func TestAPlaceBesideTheWindowNamesAWholeFolderOfWindows(t *testing.T) {
	for folder, good := range map[string]bool{
		`C:\Users\me\my code`: true, `d:/code`: true, `C:\`: true, `\\server\share\code`: true,
		"": false, "code": false, `C:code`: false, `\code`: false, "/home/me": false, "--icon": false,
	} {
		if why := (domain.Place{Beside: true, Program: `C:\qbs\qbs.exe`, Folder: folder}).Refusal(); (why == "") != good {
			t.Errorf("%q: got %q", folder, why)
		}
	}
}

func TestWindowsFolderHasOneWindowHoweverItIsWritten(t *testing.T) {
	place := domain.Place{Beside: true, Folder: `C:\Users\me\code`}
	for folder, same := range map[string]bool{`c:\users\ME\Code\`: true, "C:/Users/me/code": true, `C:\Users\me\code2`: false,
		`C:\Users\me\.\code`: true, `C:\Users\\me\code`: true, `C:\Users\me\x\..\code`: true} {
		if other := (domain.Place{Beside: true, Folder: folder}); (other.ID() == place.ID()) != same {
			t.Errorf("%s shares the window: %v", folder, !same)
		}
	}
	if inWSL := (domain.Place{Distribution: "Ubuntu", Folder: place.Folder}); inWSL.ID() == place.ID() {
		t.Error("a qbs in WSL shares the window")
	}
}
