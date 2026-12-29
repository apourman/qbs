package data

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	said, err := output(exec.CommandContext(ctx, path, "--version"))
	if err != nil {
		return "", err
	}
	version, ok := strings.CutPrefix(said, "qbs ")
	if !ok || strings.ContainsAny(version, " \n") {
		return "", fmt.Errorf("%s does not say which qbs it is", path)
	}
	return version, nil
}
