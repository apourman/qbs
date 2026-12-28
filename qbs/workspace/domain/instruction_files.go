package domain

// InstructionFiles finds where each harness reads user-level instructions.
type InstructionFiles interface {
	// InstructionFiles returns the rules file QBS owns for Claude and the
	// shared AGENTS.md files where QBS keeps only a marked block.
	InstructionFiles() (rules string, shared []string, err error)
}
