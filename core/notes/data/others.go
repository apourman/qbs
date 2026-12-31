package data

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// claudeName is what Claude calls its folder about the code at path.
func claudeName(path string) string { return special.ReplaceAllString(path, "-") }

// called is claudeName as the disk here tells folders apart: Windows takes two names that differ
// only in capitals for one.
func called(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(claudeName(path))
	}
	return claudeName(path)
}

// withOthers adds to kept, when it is the folder that Claude names after project, the other
// folders that it has that name for: those that are on this computer, and those that Claude
// remembers it ran in, by the logs there and its list of projects.
func (d Disk) withOthers(project string, kept notes.Kept) notes.Kept {
	if kept.Dir != filepath.Join(d.sessions(project), "memory") {
		return kept
	}
	name := called(project)
	dirs := namedBelow(filepath.VolumeName(project)+string(filepath.Separator), name)
	logs, _ := filepath.Glob(filepath.Join(d.sessions(project), "*.jsonl"))
	for _, log := range logs {
		if file, err := os.Open(log); err == nil {
			dirs = append(dirs, startedIn(file))
			file.Close()
		}
	}
	list, _ := os.ReadFile(filepath.Join(d.Home, ".claude.json")) // none when Claude never ran
	for _, dir := range append(dirs, listedIn(list)...) {
		if dir == "" || called(dir) != name {
			continue
		}
		if dir = filepath.Clean(dir); dir != filepath.Clean(project) && !shared.SameFolder(dir, project) {
			kept.Others = append(kept.Others, dir)
		}
	}
	slices.Sort(kept.Others)
	kept.Others = slices.Compact(kept.Others)
	return kept
}

// namedBelow returns the folders below dir that Claude calls name.
func namedBelow(dir, name string) (found []string) {
	entries, _ := os.ReadDir(dir) // what may not be read, Claude does not run in
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		switch as := called(path); {
		case as == name:
			found = append(found, path)
		case strings.HasPrefix(name, as+"-"):
			found = append(found, namedBelow(path, name)...)
		}
	}
	return found
}

// startedIn returns the folder that a session of Claude's began in, which the first lines of its
// log say, or "".
func startedIn(log io.Reader) string {
	// ponytail: a log with more than this before the folder is not told apart.
	read := json.NewDecoder(io.LimitReader(log, 16<<20))
	for {
		var line struct{ Cwd string }
		if read.Decode(&line) != nil {
			return ""
		}
		if line.Cwd != "" {
			return line.Cwd
		}
	}
}

// listedIn returns the folders that Claude's list of projects, ~/.claude.json, names.
func listedIn(list []byte) (dirs []string) {
	var all struct{ Projects map[string]json.RawMessage }
	if json.Unmarshal(list, &all) == nil {
		for dir := range all.Projects {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}
