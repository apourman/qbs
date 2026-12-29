package qbs_test

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunHelpAndVersion(t *testing.T) {
	for _, args := range [][]string{{}, {"help"}, {"--help"}} {
		var out bytes.Buffer
		if err := run(args, &out, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "qbs init") {
			t.Errorf("help for %v = %q", args, out.String())
		}
		if !strings.Contains(out.String(), "qbs skills import") {
			t.Errorf("help for %v is missing current commands: %q", args, out.String())
		}
	}
	var out bytes.Buffer
	if err := run([]string{"--version"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "qbs "+version+"\n" {
		t.Errorf("version = %q", got)
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	err := run([]string{"wat"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), `unknown command "wat"`) {
		t.Fatalf("error = %v", err)
	}
}

func TestRunRejectsRemovedWorktreeCommands(t *testing.T) {
	for _, command := range []string{"provision", "task", "tasks"} {
		err := run([]string{command}, &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), `unknown command "`+command+`"`) {
			t.Errorf("error for %s = %v", command, err)
		}
	}
}
