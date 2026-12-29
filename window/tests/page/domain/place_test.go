package domain_test

import (
	"testing"

	"github.com/apourman/qbs/window/page/domain"
)

func TestAPlaceNamesADistributionAndTwoAbsolutePaths(t *testing.T) {
	good := domain.Place{Distribution: "Ubuntu-24.04", Program: "/usr/bin/qbs", Folder: "/home/me/my code"}
	if why := good.Refusal(); why != "" {
		t.Errorf("a good place was refused: %s", why)
	}
	for name, change := range map[string]func(*domain.Place){
		"no distribution":             func(p *domain.Place) { p.Distribution = "" },
		"an option for one":           func(p *domain.Place) { p.Distribution = "--shutdown" },
		"a second word in one":        func(p *domain.Place) { p.Distribution = "Ubuntu --shutdown" },
		"a program looked up by name": func(p *domain.Place) { p.Program = "qbs" },
		"no folder":                   func(p *domain.Place) { p.Folder = "" },
		"a folder of two lines":       func(p *domain.Place) { p.Folder = "/home\n/me" },
	} {
		place := good
		change(&place)
		if place.Refusal() == "" {
			t.Errorf("%s: not refused", name)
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
