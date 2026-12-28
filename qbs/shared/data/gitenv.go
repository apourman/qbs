// Package data holds what features share to reach this computer.
package data

import (
	"os"
	"slices"
	"strings"
)

// elsewhere are the variables that have Git use another repository than that of
// the folder it runs in, or other parts of one. They are those of git rev-parse
// --local-env-vars, without the two that carry the settings given to git -c.
var elsewhere = []string{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_CONFIG", "GIT_DIR",
	"GIT_GRAFT_FILE", "GIT_IMPLICIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_NO_REPLACE_OBJECTS",
	"GIT_OBJECT_DIRECTORY", "GIT_PREFIX", "GIT_REPLACE_REF_BASE", "GIT_SHALLOW_FILE",
	"GIT_WORK_TREE",
}

// GitEnviron is the environment to start Git in. A Git hook or alias sets
// variables that would have it act on the repository qbs was started from.
func GitEnviron() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(elsewhere, name)
	})
}
