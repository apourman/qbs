package presentation_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/selfupdate/presentation"
)

// updateQbs is the use case as a function.
type updateQbs func(version string) (string, error)

func (u updateQbs) Execute(version string) (string, error) { return u(version) }

func TestRunInstallsTheRequestedVersion(t *testing.T) {
	var asked []string
	update := updateQbs(func(version string) (string, error) {
		asked = append(asked, version)
		return "1.2.3", nil
	})
	var out bytes.Buffer
	for _, args := range [][]string{{}, {"v1.2.3"}} {
		if err := presentation.Run(update, args, &out); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(asked, ",") != ",v1.2.3" {
		t.Errorf("asked for %q", asked)
	}
	if out.String() != "updated qbs to 1.2.3\nupdated qbs to 1.2.3\n" {
		t.Errorf("output = %q", out.String())
	}
	err := presentation.Run(updateQbs(func(string) (string, error) {
		t.Fatal("updated with two versions")
		return "", nil
	}), []string{"1", "2"}, &out)
	if err == nil || !strings.Contains(err.Error(), "update accepts an optional version") {
		t.Errorf("error = %v", err)
	}
}
