package domain

import (
	"bytes"
	"slices"
)

// LegacyFile is a per-repository instruction file that older QBS versions
// wrote before instructions moved to global harness files.
type LegacyFile struct {
	// Name is the file's name in the repository root.
	Name string
	// Templates name what those versions wrote to it.
	Templates []string
}

// LegacyFiles lists every such file.
var LegacyFiles = []LegacyFile{
	{"AGENTS.md", []string{"legacy/qbs-agents-v1.md", "legacy/qbs-agents-v2.md"}},
	{"CLAUDE.md", []string{"legacy/qbs-claude-v1.md", "legacy/qbs-claude-v2.md"}},
}

// Instructions says whose an instruction file in a repository is.
type Instructions int

const (
	// UsersOwn is a file QBS did not write.
	UsersOwn Instructions = iota
	// Untouched is an exact copy of what an older QBS wrote, so nothing is
	// lost by removing it.
	Untouched
	// Edited is a file an older QBS wrote and the user changed since.
	Edited
)

// Judge says whose data is, given what older versions wrote to that file.
func Judge(data []byte, written [][]byte) Instructions {
	switch {
	case slices.ContainsFunc(written, func(w []byte) bool { return bytes.Equal(data, w) }):
		return Untouched
	case bytes.HasPrefix(data, []byte("<!-- qbs-managed-instruction:")):
		return Edited
	}
	return UsersOwn
}
