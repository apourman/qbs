package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/apourman/qbs/internal/adapters/in/cli"
)

func TestRunHelpAndVersion(t *testing.T) {
	for _, args := range [][]string{{}, {"help"}, {"--help"}} {
		var out bytes.Buffer
		if err := (cli.Commands{}).Run(args, nil, &out, &bytes.Buffer{}); err != nil {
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
	if err := (cli.Commands{Version: "1.2.3"}).Run([]string{"--version"}, nil, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "qbs 1.2.3\n" {
		t.Errorf("version = %q", got)
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	err := cli.Commands{}.Run([]string{"wat"}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), `unknown command "wat"`) {
		t.Fatalf("error = %v", err)
	}
}

func TestRunRejectsRemovedWorktreeCommands(t *testing.T) {
	for _, command := range []string{"provision", "task", "tasks"} {
		err := cli.Commands{}.Run([]string{command}, nil, &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), `unknown command "`+command+`"`) {
			t.Errorf("error for %s = %v", command, err)
		}
	}
}
