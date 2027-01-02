package data

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// Still are the settings that keep Git from running anything of a project's, or going on in
// the background once it ended. A project may have hooks or filters that are files of the
// project, which a worker can have changed, so Git runs none of them when qbs uses it there
// without the user asking.
var Still = []string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "submodule.recurse=false"}

// Off returns settings that switch off everything that has a name of its own in the settings
// of dir that match pattern, by setting each of how for it.
func Off(ctx context.Context, dir, pattern string, how ...string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append(slices.Clone(Still), "config", "--name-only", "--get-regexp", pattern)...)
	cmd.Dir, cmd.Env = dir, append(GitEnviron(), "LC_ALL=C")
	cmd.WaitDelay = time.Second
	var problem strings.Builder
	cmd.Stderr = &problem
	names, err := cmd.Output()
	// 1 is that there is none.
	if exit, ok := errors.AsType[*exec.ExitError](err); err != nil && !(ok && exit.ExitCode() == 1) {
		return nil, fmt.Errorf("git config: %w %s", err, strings.TrimSpace(problem.String()))
	}
	var settings []string
	for name := range strings.Lines(string(names)) {
		name = strings.TrimSpace(name)
		one := name[:strings.LastIndex(name, ".")]
		if strings.Contains(one, "=") {
			return nil, fmt.Errorf("the Git setting %s has a name that qbs cannot switch off", name)
		}
		for _, setting := range how {
			settings = append(settings, "-c", one+"."+setting)
		}
	}
	return settings, nil
}
