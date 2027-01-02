//go:build !windows

package data

import overview "github.com/apourman/qbs/core/overview/domain"

// Progress shows the progress box of Windows.
type Progress struct{}

// Open implements domain.ProgressBoxes: only Windows has this box.
func (*Progress) Open(overview.Progress) func() { return func() {} }

func (*Progress) reached(int64, int64) {}
