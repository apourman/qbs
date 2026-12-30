package tests

import (
	"os"
	"testing"

	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestScratch(t *testing.T) {
	small := shared.SandboxSize{Memory: 1, MostMemory: 2, Disk: 8}
	aWorkerInARealSandbox(t.Context(), t, &files.Counted{Sandboxes: files.Microsandbox{Dir: os.Getenv("SCRATCH_SANDBOXES")}, Memory: files.MemoryHere, Size: func() (shared.SandboxSize, error) { return small, nil }}, small)
}
