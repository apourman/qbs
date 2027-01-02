package data

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	overview "github.com/apourman/qbs/core/overview/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// Tags reads releases from the tags of a project's Git repository.
type Tags struct{}

// mostReleases keeps the page of a project with thousands of tags usable.
const mostReleases = 200

// Releases implements overview.Releases.
func (Tags) Releases(project overview.Project) ([]overview.Release, error) {
	// Your own notes have no code, and Git would answer for the folder that qbs runs in.
	if project.Dir == "" {
		return nil, nil
	}
	// Git would otherwise answer for a repository around the project.
	if _, err := os.Lstat(filepath.Join(project.Dir, ".git")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	cmd := exec.Command("git", "-C", project.Dir, "--no-optional-locks", "for-each-ref", fmt.Sprintf("--count=%d", mostReleases), "--sort=-creatordate",
		"--format=%(refname:strip=2)%00%(creatordate:unix)%00%(if:equals=tag)%(objecttype)%(then)%(contents:subject)%(end)", "refs/tags")
	cmd.Env = shared.GitEnviron()
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("Git could not list the tags of %s: %w", project.Name, err)
	}
	var releases []overview.Release
	for line := range strings.Lines(string(out)) {
		parts := strings.SplitN(strings.TrimRight(line, "\r\n"), "\x00", 3)
		if len(parts) != 3 {
			continue
		}
		seconds, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			continue // a tag of something that has no date
		}
		releases = append(releases, overview.Release{Name: parts[0], At: time.Unix(seconds, 0), About: parts[2]})
	}
	return releases, nil
}
