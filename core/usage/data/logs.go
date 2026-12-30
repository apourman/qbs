// Package data reads the logs Claude Code and Codex keep on this computer. They
// hold private conversations, so only the fields named in this package leave a
// line, and no error quotes one.
package data

import (
	"bufio"
	"cmp"
	"errors"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	usage "github.com/apourman/qbs/core/usage/domain"
)

// Logs is the logs of the user who runs qbs. It implements usage.Logs.
type Logs struct{}

// Entries reads the logs changed since then, several at once.
func (Logs) Entries(since time.Time) ([]usage.Entry, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	type log struct {
		path string
		read func(path string, since time.Time) ([]usage.Entry, error)
	}
	var logs []log
	for _, agent := range []log{
		{filepath.Join(cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")), "projects"), claudeEntries},
		{filepath.Join(cmp.Or(os.Getenv("CODEX_HOME"), filepath.Join(home, ".codex")), "sessions"), codexEntries},
	} {
		paths, err := changed(agent.path, since)
		if err != nil {
			return nil, err
		}
		for _, path := range paths {
			logs = append(logs, log{path, agent.read})
		}
	}
	found, errs := make([][]usage.Entry, len(logs)), make([]error, len(logs))
	var readers sync.WaitGroup
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i, log := range logs {
		slots <- struct{}{}
		readers.Go(func() {
			found[i], errs[i] = log.read(log.path, since)
			if errors.Is(errs[i], fs.ErrNotExist) {
				errs[i] = nil // an agent may delete an old log at any time
			}
			<-slots
		})
	}
	readers.Wait()
	return slices.Concat(found...), errors.Join(errs...)
}

// changed lists the logs in dir written to since then. An agent that was never
// used has no dir.
func changed(dir string, since time.Time) ([]string, error) {
	// WalkDir does not follow a link, not even as the folder to walk.
	dir, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() && filepath.Ext(path) == ".jsonl" {
			var info fs.FileInfo
			if info, err = entry.Info(); err == nil && !info.ModTime().Before(since) {
				paths = append(paths, path)
			}
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
	return paths, err
}

// eachLine calls visit with each line of the file at path, however long. The
// line is overwritten once visit returns.
func eachLine(path string, visit func(line []byte)) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Buffer(make([]byte, 1<<20), math.MaxInt)
	for lines.Scan() {
		visit(lines.Bytes())
	}
	return lines.Err()
}

// worktreeMark is where Claude Code keeps a project's worktrees.
const worktreeMark = "/.claude/worktrees/"

// Project returns the main checkout of the repository holding folder. A removed
// worktree counts towards the project it was in, and any other folder is a
// project of its own.
func (Logs) Project(folder string) string {
	outside := folder
	if before, _, removed := strings.Cut(filepath.ToSlash(folder), worktreeMark); removed {
		outside = filepath.FromSlash(before)
	}
	if _, err := os.Stat(folder); err != nil {
		folder = outside
	}
	// Git would take a relative folder to be in the current one.
	if !filepath.IsAbs(folder) {
		return folder
	}
	common, err := revParse(folder, "--git-common-dir")
	// A submodule's Git folder is inside its superproject's.
	if err == nil && strings.Contains(common, "/.git/modules/") {
		common, err = revParse(folder, "--show-toplevel")
	}
	if err != nil {
		return outside
	}
	// A bare repository is its own folder, whatever its name ends in.
	return filepath.Clean(strings.TrimSuffix(common, "/.git"))
}

// revParse asks Git for a path of the repository holding folder. The folder
// comes out of a log. rev-parse runs none of the programs that a repository's
// configuration can name; other Git commands may.
func revParse(folder, what string) (string, error) {
	cmd := exec.Command("git", "-C", folder, "rev-parse", "--path-format=absolute", what)
	// Inside a Git hook these would point at one repository.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "GIT_") })
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
