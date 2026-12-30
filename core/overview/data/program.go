package data

import (
	"os"
	"time"

	shared "github.com/apourman/qbs/core/shared/data"
)

// Program is the file this program was started from.
type Program struct{}

// Built returns when the file last changed.
func (Program) Built() time.Time {
	path, err := os.Executable()
	if err != nil {
		return time.Time{}
	}
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// Version runs the file that is there now, for the version it prints.
func (Program) Version() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return shared.VersionOf(path)
}
