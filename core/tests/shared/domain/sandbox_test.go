package domain_test

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// here is a whole path on this system.
func here(name string) string {
	if runtime.GOOS == "windows" {
		return `C:\work\` + name
	}
	return "/work/" + name
}

func TestASandboxThatCannotBeStarted(t *testing.T) {
	folder := func(here, inside string) shared.Sandbox {
		return shared.Sandbox{Name: "worker-1", Folders: []shared.SharedFolder{{Here: here, Inside: inside}}}
	}
	for name, c := range map[string]struct {
		sandbox shared.Sandbox
		ok      bool
	}{
		"a folder":                          {folder(here("code"), "/project"), true},
		"no name":                           {shared.Sandbox{}, false},
		"a name that is an option":          {shared.Sandbox{Name: "--replace"}, false},
		"a name with a space":               {shared.Sandbox{Name: "a b"}, false},
		"part of a path here":               {folder("code", "/project"), false},
		"part of a path inside":             {folder(here("code"), "project"), false},
		"over the whole sandbox":            {folder(here("code"), "/x/.."), false},
		"a name that would add an option":   {folder(here("code:/project:rw"), "/project"), false},
		"a place that would add an option":  {folder(here("code"), "/project:rw"), false},
		"a comma, which parts the options":  {folder(here("a,b"), "/project"), false},
		"a semicolon, which does the same":  {folder(here("a;b"), "/project"), false},
		"a space, which is part of a name ": {folder(here("a b"), "/project"), true},
	} {
		if refusal := c.sandbox.Refusal(); (refusal == "") != c.ok {
			t.Errorf("%s: %q", name, refusal)
		}
	}
	if !filepath.IsAbs(here("code")) {
		t.Error("the paths here are not whole")
	}
}

func TestRoomForASandbox(t *testing.T) {
	const gb = 1024
	made := func(memory ...int) (all []shared.MadeSandbox) {
		for _, m := range memory {
			all = append(all, shared.MadeSandbox{Running: true, MemoryMB: m * gb})
		}
		return append(all, shared.MadeSandbox{Name: "stopped", MemoryMB: 64 * gb})
	}
	computer := shared.ComputerMemory{TotalMB: 16 * gb, FreeMB: 12 * gb}
	for name, c := range map[string]struct {
		computer shared.ComputerMemory
		made     []shared.MadeSandbox
		says     string
	}{
		"the first":                              {computer, made(), ""},
		"the third":                              {computer, made(4, 4), ""},
		"the fourth, though 12 GB look free":     {computer, made(4, 4, 4), "16 GB, of which it keeps 2 GB, and 3 running with 12 GB"},
		"one beside others that use the memory":  {shared.ComputerMemory{TotalMB: 16 * gb, FreeMB: 2560}, made(), "Only 2.5 GB is free now"},
		"the first on a computer too small":      {shared.ComputerMemory{TotalMB: 4 * gb, FreeMB: 4 * gb}, nil, "This computer has 4 GB, of which it keeps 2 GB."},
		"the third, when one grew to all it may": {computer, made(8, 4), "2 running with 12 GB"},
	} {
		err := c.computer.Room(4*gb, c.made)
		var full shared.NoRoom
		if c.says == "" && err != nil || c.says != "" && (!errors.As(err, &full) || !strings.Contains(err.Error(), c.says)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSizesNoSandboxCanHave(t *testing.T) {
	computer := shared.ComputerMemory{TotalMB: 16 * 1024}
	for _, c := range []struct {
		size shared.SandboxSize
		says string
	}{
		{shared.UsualSandboxSize, ""},
		{shared.SandboxSize{Memory: 14, MostMemory: 14, Disk: 8}, ""},
		{shared.SandboxSize{Memory: 0, MostMemory: 8, Disk: 32}, "at least 1 GB"},
		{shared.SandboxSize{Memory: 15, MostMemory: 15, Disk: 32}, "14 GB at most"},
		{shared.SandboxSize{Memory: 4, MostMemory: 2, Disk: 32}, "less memory than it starts with"},
		{shared.SandboxSize{Memory: 4, MostMemory: 8, Disk: 4}, "between 8 and 2048"},
	} {
		if refusal := c.size.Refusal(computer); (refusal == "") != (c.says == "") || !strings.Contains(refusal, c.says) {
			t.Errorf("%+v: %q", c.size, refusal)
		}
	}
}
