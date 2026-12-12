// Package agentfiles reads qbs's embedded agent catalog and keeps the agent
// files generated from it in each harness's per-user directory.
package agentfiles

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"

	"github.com/apourman/qbs/internal/domain/agents"
	"gopkg.in/yaml.v3"
)

//go:embed definitions.yaml
var definitions []byte

// Canonical loads the embedded, tracked agent catalog.
func Canonical() (agents.Catalog, error) { return Parse(definitions) }

// Parse strictly decodes and validates an agent catalog.
func Parse(data []byte) (agents.Catalog, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var catalog agents.Catalog
	if err := decoder.Decode(&catalog); err != nil {
		return agents.Catalog{}, fmt.Errorf("parse agent definitions: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return agents.Catalog{}, errors.New("parse agent definitions: multiple YAML documents are not allowed")
		}
		return agents.Catalog{}, fmt.Errorf("parse agent definitions: %w", err)
	}
	if err := catalog.Validate(); err != nil {
		return agents.Catalog{}, err
	}
	return catalog, nil
}
