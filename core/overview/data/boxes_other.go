//go:build !windows

package data

import (
	"errors"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// Boxes shows boxes of Windows.
type Boxes struct{}

// Show implements domain.Boxes.
func (Boxes) Show(overview.Box) (bool, error) {
	return false, errors.New("only Windows has these boxes")
}
