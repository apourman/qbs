package tests

import (
	"os"
	"testing"

	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestLocal234(t *testing.T) {
	dir := os.Getenv("LOCAL234")
	if dir == "" {
		t.Skip()
	}
	small := shared.SandboxSize{Memory: 1, MostMemory: 2, Disk: 8}
	sandboxes := &files.Counted{Sandboxes: files.Microsandbox{Dir: dir}, Memory: files.MemoryHere, Size: func() (shared.SandboxSize, error) { return small, nil }}
	if os.Getenv("WHAT") != "worker" {
		aChatInARealSandbox(t.Context(), t, sandboxes, small)
		return
	}
	aWorkerInARealSandbox(t.Context(), t, sandboxes, small)
}
