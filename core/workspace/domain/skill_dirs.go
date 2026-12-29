package domain

// SkillDirs reads where the installed skills are. The skills feature owns the
// answer; the composition root wires it in.
type SkillDirs interface {
	// Dirs returns the per-user skill catalog and the harness directories it
	// syncs to.
	Dirs() (catalog string, targets []string, err error)
}
