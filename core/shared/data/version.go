package data

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// VersionOf starts the qbs at path for the version it prints, as contracts/finish-update.md
// describes. It fails for a file that does not start, or is no qbs.
func VersionOf(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	said, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("start %s: %w", path, err)
	}
	version, ok := strings.CutPrefix(strings.TrimSpace(string(said)), "qbs ")
	if !ok || strings.ContainsAny(version, " \n") {
		return "", fmt.Errorf("%s does not say which qbs it is", path)
	}
	return version, nil
}
