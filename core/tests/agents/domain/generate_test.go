package domain_test

import (
	"strings"
	"testing"

	agentfiles "github.com/apourman/qbs/core/agents/data"
	agents "github.com/apourman/qbs/core/agents/domain"
)

func TestIsGeneratedReadsPastWhatWindowsEditorsAdd(t *testing.T) {
	catalog, err := agentfiles.BuiltinCatalog{}.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, harness := range []agents.Harness{agents.Codex, agents.OpenCode, agents.Claude} {
		files, err := agents.Generate(catalog, harness)
		if err != nil {
			t.Fatal(err)
		}
		saved := "\ufeff" + strings.ReplaceAll(string(files[0].Data), "\n", "\r\n")
		if !agents.IsGenerated([]byte(saved)) {
			t.Errorf("%s is no longer qbs's once saved with a byte order mark and CRLF", files[0].Path)
		}
	}
}
