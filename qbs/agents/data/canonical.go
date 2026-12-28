// Package data reads qbs's embedded agent catalog and keeps the agent
// files generated from it in each harness's per-user directory.
package data

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"

	agents "github.com/apourman/qbs/qbs/agents/domain"
	"gopkg.in/yaml.v3"
)

//go:embed definitions.yaml
var definitions []byte

// BuiltinCatalog is the agent catalog this release ships.
type BuiltinCatalog struct{}

// Load returns the embedded catalog.
func (BuiltinCatalog) Load() (agents.Catalog, error) { return Canonical() }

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
