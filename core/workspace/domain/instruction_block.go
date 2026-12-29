package domain

import (
	"fmt"
	"strings"
)

const (
	instructionBlockStart = "<!-- qbs:begin -->"
	instructionBlockEnd   = "<!-- qbs:end -->"
)

// HasInstructionBlock reports whether content holds QBS's marked block, or a part of it.
func HasInstructionBlock(content string) bool {
	return strings.Contains(content, instructionBlockStart) || strings.Contains(content, instructionBlockEnd)
}

// WithInstructionBlock returns the content of a file the user also edits with
// data as QBS's marked block: in place of the block it has, or else after the
// rest, which stays untouched.
func WithInstructionBlock(content string, data []byte) (string, error) {
	block := instructionBlockStart + "\n" + string(data) + instructionBlockEnd + "\n"
	start := strings.Index(content, instructionBlockStart)
	end := strings.Index(content, instructionBlockEnd)
	switch {
	case start >= 0 && end > start:
		end += len(instructionBlockEnd)
		if end < len(content) && content[end] == '\n' {
			end++
		}
		return content[:start] + block + content[end:], nil
	case start >= 0 || end >= 0:
		return "", fmt.Errorf("found an incomplete QBS block; restore both %s and %s or remove both", instructionBlockStart, instructionBlockEnd)
	case content == "":
		return block, nil
	}
	return strings.TrimRight(content, "\n") + "\n\n" + block, nil
}
