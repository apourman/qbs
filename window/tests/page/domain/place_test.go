package domain_test

import (
	"strings"
	"testing"

	"github.com/apourman/qbs/window/page/domain"
)

func TestAPlaceNamesADistributionAndTwoAbsolutePaths(t *testing.T) {
	good := domain.Place{Distribution: "Ubuntu-24.04", Program: "/usr/bin/qbs", Folder: "/home/me/my code"}
	if why := good.Refusal(); why != "" {
		t.Errorf("a good place was refused: %s", why)
	}
	for name, c := range map[string]struct {
		change func(*domain.Place)
		says   string // a part of the sentence
	}{
		"no distribution":             {func(p *domain.Place) { p.Distribution = "" }, "name of a WSL distribution"},
		"an option for one":           {func(p *domain.Place) { p.Distribution = "--shutdown" }, "name of a WSL distribution"},
		"a second word in one":        {func(p *domain.Place) { p.Distribution = "Ubuntu --shutdown" }, "name of a WSL distribution"},
		"a quote in one":              {func(p *domain.Place) { p.Distribution = `Ubuntu"` }, "name of a WSL distribution"},
		"a backslash in one":          {func(p *domain.Place) { p.Distribution = `Ubuntu\` }, "name of a WSL distribution"},
		"a command in one":            {func(p *domain.Place) { p.Distribution = "Ubuntu;id" }, "name of a WSL distribution"},
		"a variable in one":           {func(p *domain.Place) { p.Distribution = "$HOME" }, "name of a WSL distribution"},
		"a distribution of two lines": {func(p *domain.Place) { p.Distribution = "Ubuntu\n" }, "name of a WSL distribution"},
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
