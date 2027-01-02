package tests

import (
	"strings"
	"testing"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	projects "github.com/apourman/qbs/core/projects/domain"
)

// A worker builds the first item, so that may send nobody to a skill that a worker lacks,
// which also keeps it from saying how to ship.
func TestNoFirstItemNamesASkillThatAWorkerLacks(t *testing.T) {
	for _, code := range []projects.CodeHome{projects.OnServer, projects.OnGitHub, projects.OnlyHere} {
		for _, withQbs := range []bool{false, true} {
			for _, work := range (projects.NewProject{Name: "Box", About: "A box.", Code: code}).FirstWork(withQbs) {
				for skill := range lanes.Unfit {
					if strings.Contains(work.Text, "`"+skill+"`") {
						t.Errorf("code %s, with qbs %v: %q names %s:\n%s", code, withQbs, work.Title, skill, work.Text)
					}
				}
			}
		}
	}
}
