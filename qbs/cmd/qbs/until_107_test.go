package main

import (
	"testing"

	"github.com/apourman/qbs/qbs/tests/machine"
)

// For board_integration_test.go, which moves once item 107 has merged.
func projects(t *testing.T, files map[string]string) string { return machine.Projects(t, files) }

func runGit(t *testing.T, dir string, args ...string) { machine.Git(t, dir, args...) }
