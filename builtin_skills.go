package qbs

import (
	"embed"
	"io/fs"
)

// Notices is THIRD_PARTY_NOTICES.md, which goes with the programs qbs installs.
//
//go:embed THIRD_PARTY_NOTICES.md
var Notices []byte

// Licence is LICENSE, which is installed beside them.
//
//go:embed LICENSE
var Licence []byte

//go:embed all:.agents/skills
var builtinSkillFiles embed.FS

// BuiltinSkills returns the skill catalog shipped in this QBS release.
func BuiltinSkills() fs.FS {
	files, err := fs.Sub(builtinSkillFiles, ".agents/skills")
	if err != nil {
		panic(err)
	}
	return files
}
