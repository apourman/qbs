package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/data"
	names "github.com/apourman/qbs/core/shared/domain"
)

// ClaudeSettings are those of this computer. What was in the files that qbs changed is
// remembered beside Moves, which are those of the memories.
type ClaudeSettings struct {
	Moves Moves
	// EachTree says that Claude looks for a project's settings in every worktree by itself, as
	// it does on Windows. Elsewhere all of them have those of the primary checkout.
	EachTree bool
}

// change is what qbs did to one settings file.
type change struct {
	File string
	// Made says that qbs made the file, and MadeFolder its folder too.
	Made, MadeFolder bool `json:",omitempty"`
	// Was is the value of the setting before, as it was written, or "".
	Was string `json:",omitempty"`
	// Set is the folder that it names since.
	Set string
	// Hidden is the file of Git's that has HiddenBy at its end since, or "".
	Hidden, HiddenBy string `json:",omitempty"`
}

// hiding is how Git is told to leave the settings alone. Claude itself says it so.
const hiding = "**/.claude/settings.local.json"

// localSettings is the settings file for the project or worktree in dir and this computer alone.
func localSettings(dir string) string { return filepath.Join(dir, ".claude", "settings.local.json") }

// folderIn returns the folder that value, a setting as it is written, names, or "" when Claude
// makes nothing of it.
func (d Disk) folderIn(value []byte) string {
	var dir string
	if json.Unmarshal(value, &dir) != nil {
		return ""
	}
	if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		dir = filepath.Join(d.Home, filepath.FromSlash(rest))
	}
	if dir = filepath.FromSlash(dir); !filepath.IsAbs(dir) {
		return ""
	}
	return filepath.Clean(dir)
}

// named returns the folder that the settings file at path names, or "".
func (d Disk) named(path string) string {
	text, err := settingsText(path)
	if err != nil {
		return ""
	}
	members, err := membersOf(text)
	if i := setting(members); err == nil && i >= 0 {
		return d.folderIn(text[members[i].value:members[i].end])
	}
	return ""
}

// settingsText reads the settings file at path. Reading anything but a file, such as a pipe,
// could take forever.
func settingsText(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is no ordinary file", path)
	}
	return os.ReadFile(path)
}

// keeps returns where Claude keeps the memories of project when its settings for this computer
// alone name the folder local. The narrower settings count first.
func (d Disk) keeps(project, local string) notes.Kept {
	if local != "" {
		return notes.Kept{Dir: local}
	}
	if dir := d.named(filepath.Join(project, ".claude", "settings.json")); dir != "" {
		return notes.Kept{Dir: dir}
	}
	if dir := d.named(filepath.Join(d.Home, ".claude", "settings.json")); dir != "" {
		return notes.Kept{Dir: dir, ForAll: true}
	}
	return notes.Kept{Dir: filepath.Join(d.sessions(project), "memory")}
}

// Keeps implements notes.ClaudeSettings.
func (c ClaudeSettings) Keeps(project string) notes.Kept {
	return c.Moves.keeps(project, c.Moves.named(localSettings(project)))
}

// Own implements notes.ClaudeSettings.
func (c ClaudeSettings) Own(project string) notes.Kept {
	at := localSettings(project)
	local := c.Moves.named(at)
	changes, _ := c.remembered(project)
	if i := slices.IndexFunc(changes, func(done change) bool { return done.File == at && done.Set == local }); i >= 0 {
		local = c.Moves.folderIn([]byte(changes[i].Was))
	}
	return c.Moves.keeps(project, local)
}

// Real implements notes.ClaudeSettings.
func (ClaudeSettings) Real(dir string) string {
	for at, rest := dir, ""; ; {
		if real, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(real, rest)
		}
		up := filepath.Dir(at)
		if up == at {
			return dir
		}
		at, rest = up, filepath.Join(filepath.Base(at), rest)
	}
}

// files returns where Claude looks for the settings of project, the primary checkout first.
func (c ClaudeSettings) files(project string) []string {
	files := []string{localSettings(project)}
	if !c.EachTree {
		return files
	}
	out, _ := git(project, "worktree", "list", "--porcelain", "-z") // none without Git
	for entry := range strings.SplitSeq(string(out), "\x00") {
		dir, ok := strings.CutPrefix(entry, "worktree ")
		if dir = filepath.FromSlash(dir); !ok || !shared.OtherFolder(dir, project) {
			continue
		}
		files = append(files, localSettings(dir))
	}
	return files
}

func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir, "--no-optional-locks"}, args...)...)
	cmd.Env = shared.GitEnviron()
	return cmd.Output()
}

// Missing implements notes.ClaudeSettings.
func (c ClaudeSettings) Missing(project, dir string) ([]notes.Setting, error) {
	var missing []notes.Setting
	told := map[string]bool{}
	for _, file := range c.files(project) {
		was := c.Moves.named(file)
		if was == dir {
			continue
		}
		_, err := os.Lstat(file)
		setting := notes.Setting{File: file, New: errors.Is(err, fs.ErrNotExist), Line: names.MemoryLine(dir), Was: was}
		if c.Moves.Linked(file) || c.Moves.Linked(filepath.Dir(file)) {
			return nil, notes.Refused(fmt.Sprintf("%s is a link, or in one, so qbs does not write there. Nothing was changed.", file))
		}
		if !setting.New {
			text, err := settingsText(file)
			if err != nil {
				return nil, err
			}
			if _, err := membersOf(text); err != nil {
				return nil, notes.Refused(fmt.Sprintf("Claude cannot read its settings in %s. Nothing was changed. Correct that file first, or remove it.", file))
			}
		}
		missing = append(missing, setting)
		exclude, err := unhidden(file)
		if err != nil {
			return nil, err
		}
		if exclude != "" && !told[exclude] {
			told[exclude] = true
			_, err := os.Lstat(exclude)
			missing = append(missing, notes.Setting{File: exclude, New: errors.Is(err, fs.ErrNotExist), Line: hiding, ForGit: true})
		}
	}
	return missing, nil
}

// unhidden returns the file in which Git is to be told to leave the settings file alone, or ""
// when it does so already or has no part in it.
func unhidden(file string) (exclude string, err error) {
	dir := filepath.Dir(filepath.Dir(file))
	where, err := git(dir, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
	if err != nil {
		return "", nil // no repository, or no Git
	}
	if _, err := git(dir, "ls-files", "--error-unmatch", "--", ".claude/settings.local.json"); err == nil {
		return "", notes.Refused(fmt.Sprintf("The project's Git keeps %s, so a folder of this computer in it would go wherever the code goes. Nothing was changed. Take the file out of Git first: git rm --cached .claude/settings.local.json", file))
	}
	if _, err := git(dir, "check-ignore", "-q", "--", ".claude/settings.local.json"); err == nil {
		return "", nil
	}
	return filepath.FromSlash(strings.TrimSpace(string(where))), nil
}

// record is where the changes to the settings of project are remembered.
func (c ClaudeSettings) record(project string) string {
	return strings.TrimSuffix(c.Moves.file(project), ".jsonl") + ".settings.json"
}

func (c ClaudeSettings) remembered(project string) (changes []change, err error) {
	text, err := os.ReadFile(c.record(project))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &changes)
	}
	return changes, err
}

func (c ClaudeSettings) remember(project string, changes []change) error {
	text, err := json.MarshalIndent(changes, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.Moves.Dir, 0o700); err != nil {
		return err
	}
	return replace(c.record(project), text, 0o600)
}

// replace puts text in the file at path whole or not at all.
func replace(path string, text []byte, mode fs.FileMode) error {
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".qbs-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name()) // which is gone by then, unless something failed
	_, err = file.Write(text)
	_ = file.Chmod(mode) // some file systems, such as a Windows disk in WSL, keep none
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// Point implements notes.ClaudeSettings.
func (c ClaudeSettings) Point(project, dir string) error {
	missing, err := c.Missing(project, dir)
	if err != nil {
		return err
	}
	changes, err := c.remembered(project)
	if err != nil {
		return err
	}
	at := -1
	for _, setting := range missing {
		if setting.ForGit { // it comes after the file that Git is to leave alone
			err = c.hide(project, changes, at, setting.File)
		} else {
			changes, at, err = c.put(project, changes, setting.File, dir)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// put has the settings file name dir. It returns changes with that change, and where.
func (c ClaudeSettings) put(project string, changes []change, file, dir string) ([]change, int, error) {
	text, err := settingsText(file)
	made := errors.Is(err, fs.ErrNotExist)
	if made {
		text, err = []byte("{}\n"), nil
	}
	if err != nil {
		return changes, 0, err
	}
	members, err := membersOf(text)
	if err != nil {
		return changes, 0, err
	}
	now := change{File: file, Made: made, Set: dir}
	if made {
		_, err := os.Lstat(filepath.Dir(file))
		now.MadeFolder = errors.Is(err, fs.ErrNotExist)
	}
	if i := setting(members); i >= 0 {
		now.Was = string(text[members[i].value:members[i].end])
	}
	at := slices.IndexFunc(changes, func(done change) bool { return done.File == file })
	switch {
	case at < 0:
		changes, at = append(changes, now), len(changes)
	case !made && now.Was != "" && c.Moves.folderIn([]byte(now.Was)) == changes[at].Set:
		changes[at].Set = dir // what was there before qbs stays what it was
	default:
		now.Hidden, now.HiddenBy = changes[at].Hidden, changes[at].HiddenBy
		changes[at] = now
	}
	if err := c.remember(project, changes); err != nil {
		return changes, at, err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return changes, at, err
	}
	return changes, at, replace(file, putSetting(text, members, names.MemoryLine(dir)), 0o644)
}

// hide has Git leave the settings file of the change at alone, by a line in the file exclude.
func (c ClaudeSettings) hide(project string, changes []change, at int, exclude string) error {
	text, err := os.ReadFile(exclude)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	line := hiding + "\n"
	if len(text) > 0 && !bytes.HasSuffix(text, []byte("\n")) {
		line = "\n" + line
	}
	changes[at].Hidden, changes[at].HiddenBy = exclude, line
	if err := c.remember(project, changes); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		return err
	}
	return replace(exclude, append(text, line...), 0o644)
}

// Restore implements notes.ClaudeSettings. One that was cut off can be started again.
func (c ClaudeSettings) Restore(project string) (left []string, err error) {
	changes, err := c.remembered(project)
	if err != nil {
		return nil, err
	}
	for _, done := range changes {
		kept, err := c.restore(done)
		if err != nil {
			return left, err
		}
		if kept {
			left = append(left, done.File)
		}
	}
	if err := os.Remove(c.record(project)); !errors.Is(err, fs.ErrNotExist) {
		return left, err
	}
	return left, nil
}

// restore undoes one change, and returns whether it left the file since it is another by now.
func (c ClaudeSettings) restore(done change) (left bool, err error) {
	text, err := settingsText(done.File)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err == nil {
		members, err := membersOf(text)
		if err != nil {
			return true, nil
		}
		i, now := setting(members), ""
		if i >= 0 {
			now = string(text[members[i].value:members[i].end])
		}
		switch {
		case i < 0 || now == done.Was: // it was done already
		case c.Moves.folderIn([]byte(now)) != done.Set:
			return true, nil
		case done.Was != "":
			err = replace(done.File, slices.Concat(text[:members[i].value], []byte(done.Was), text[members[i].end:]), 0o644)
		case done.Made && len(members) == 1:
			if err = os.Remove(done.File); err == nil && done.MadeFolder {
				_ = os.Remove(filepath.Dir(done.File)) // it stays when something else is in it
			}
		default:
			err = replace(done.File, cut(text, members, i), 0o644)
		}
		if err != nil {
			return false, err
		}
	}
	// In a file that qbs made, Claude may have put other settings since.
	if _, err := os.Lstat(done.File); done.Hidden == "" || err == nil && done.Made {
		return false, nil
	}
	exclude, err := os.ReadFile(done.Hidden)
	if err != nil {
		return false, nil // it went with the repository
	}
	if without := bytes.Replace(exclude, []byte(done.HiddenBy), nil, 1); len(without) < len(exclude) {
		return false, replace(done.Hidden, without, 0o644)
	}
	return false, nil
}

// member is where one member of an object is in a text: its name from start on, its value from
// value to end.
type member struct {
	name              string
	start, value, end int
}

// byteOrder is what some Windows programs start a file with. Claude reads such a file too.
var byteOrder = []byte("\ufeff")

// membersOf finds the members of the one object in text, so that a change leaves all the rest
// as somebody wrote it.
func membersOf(text []byte) ([]member, error) {
	from := 0
	if bytes.HasPrefix(text, byteOrder) {
		from = len(byteOrder)
	}
	if text = text[from:]; !json.Valid(text) {
		return nil, errors.New("this is no JSON")
	}
	read := json.NewDecoder(bytes.NewReader(text))
	if open, err := read.Token(); err != nil || open != json.Delim('{') {
		return nil, errors.New("this is no JSON object")
	}
	var members []member
	for read.More() {
		last := int(read.InputOffset())
		start := last + bytes.IndexByte(text[last:], '"')
		name, err := read.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := read.Decode(&value); err != nil {
			return nil, err
		}
		end := int(read.InputOffset())
		members = append(members, member{name.(string), from + start, from + end - len(value), from + end})
	}
	return members, nil
}

// setting returns which of members is the one about memories, or -1. Of two the last counts.
func setting(members []member) int {
	for i, at := range slices.Backward(members) {
		if at.name == names.MemorySetting {
			return i
		}
	}
	return -1
}

// putSetting returns text with line as its member about memories. cut is the way back.
func putSetting(text []byte, members []member, line string) []byte {
	if i := setting(members); i >= 0 {
		_, value, _ := strings.Cut(line, ": ")
		return slices.Concat(text[:members[i].value], []byte(value), text[members[i].end:])
	}
	open := bytes.IndexByte(text, '{') + 1
	if len(members) == 0 {
		return slices.Concat(text[:open], []byte(line), text[open:])
	}
	first := members[0].start
	return slices.Concat(text[:first], []byte(line+","), text[open:first], text[first:])
}

// cut returns text without the member i.
func cut(text []byte, members []member, i int) []byte {
	from, to := members[i].start, members[i].end
	if i+1 < len(members) {
		to = members[i+1].start
	} else if i > 0 {
		from = members[i-1].end
	}
	return slices.Concat(text[:from], text[to:])
}
