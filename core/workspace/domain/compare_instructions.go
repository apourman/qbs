package domain

import (
	"errors"
	"fmt"
	"io/fs"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// CompareInstructions says whether the shared instructions are installed, in the rules file
// or as a marked block in one of files, and whether installing data again would change any of
// those. It changes no file.
func CompareInstructions(store Store, data []byte, rules string, files []string) (shared.Part, error) {
	own, err := store.Read(rules)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return shared.Part{}, fmt.Errorf("inspect %s: %w", rules, err)
	}
	installed, differs := err == nil, string(own) != string(data)
	for _, path := range files {
		existing, err := store.Read(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return shared.Part{}, fmt.Errorf("inspect %s: %w", path, err)
		}
		installed = installed || HasInstructionBlock(string(existing))
		// Half a block is not what qbs ships either, and qbs sync says what to do about it.
		content, err := WithInstructionBlock(string(existing), data)
		differs = differs || err != nil || content != string(existing)
	}
	return shared.Part{Installed: installed, Behind: installed && differs}, nil
}
