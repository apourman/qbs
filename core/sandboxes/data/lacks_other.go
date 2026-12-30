//go:build !linux && !windows

package data

import (
	"os"

	"github.com/apourman/qbs/core/sandboxes/domain"
)

func lacks() domain.Lack { return domain.NoSystem }

func taken(path string) (int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}
