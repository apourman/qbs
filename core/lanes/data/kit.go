package data

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Kit is what every worker has of the user's: the skills, the helper agents and the
// instructions, and the qbs for its sandbox. qbs puts copies of them in one folder, which
// sandboxes can only read. So nothing else beside the originals can be read there, such as the
// sign-ins of agents, and no link leads anywhere.
type Kit struct {
	// Dir is that folder, laid out as Claude reads one that is added to a project. What Codex and
	// OpenCode read in another form is below .codex and .opencode, and their scripts put links to it
	// where they look.
	Dir string
	// Skills are the folders that agents on this computer have skills in. Of two of one name
	// the first counts.
	Skills func() ([]string, error)
	// Shipped has the packaged skills, for a computer where they are not installed.
	Shipped fs.FS
	// Claude is the folder with the user's own instructions and agents for Claude, and Codex and
	// OpenCode those for them.
	Claude, Codex, OpenCode string
	// Usual are files that count where the user has none of the name, by their paths in Dir.
	Usual   func() (map[string][]byte, error)
	Program Program
	// Laying lets one worker at a time set the folder right.
	Laying *sync.Mutex
}

// Program finds a qbs that runs in a sandbox.
type Program interface {
	// Read returns it, and what names its content, or "" for that when only the content tells.
	Read(known string) (program []byte, name string, err error)
}

const (
	// mostOfOne is the size of a file up to which it comes along.
	mostOfOne = 16 << 20
	skillsIn  = ".claude/skills"
	// inOne is the file in which Codex and OpenCode have all instructions, below a folder for each.
	inOne = "AGENTS.md"
)

// lay sets the folder right, and says for the user what is not in it. Workers that run see what
// changed within seconds.
func (k Kit) lay() (kit shared.SharedFolder, lacks string, err error) {
	k.Laying.Lock()
	defer k.Laying.Unlock()
	kit = shared.SharedFolder{Here: k.Dir, Inside: lanes.Kit}
	wanted, err := k.wanted()
	if err != nil {
		return kit, "", err
	}
	if err := os.MkdirAll(filepath.Join(k.Dir, "bin"), 0o700); err != nil {
		return kit, "", err
	}
	var errs []error
	for name, content := range wanted {
		at := filepath.Join(k.Dir, filepath.FromSlash(name))
		mode := os.FileMode(0o600)
		if bytes.HasPrefix(content, []byte("#!")) {
			mode = 0o700
		}
		now, err := os.ReadFile(at)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			errs = append(errs, os.MkdirAll(filepath.Dir(at), 0o700), os.WriteFile(at, content, mode))
		case err != nil || !bytes.Equal(now, content):
			errs = append(errs, files.PutProgram(content, at, mode, nil)) // nobody reads half of it
		}
	}
	errs = append(errs, k.clear(wanted))
	if err := k.program(); err != nil {
		lacks = "The qbs in its sandbox is missing, so it cannot ask where the notes are or log an item: " + err.Error()
	}
	return kit, lacks, errors.Join(errs...)
}

// clear deletes what is in the folder and not wanted.
func (k Kit) clear(wanted map[string][]byte) error {
	var gone []string
	err := filepath.WalkDir(k.Dir, func(at string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(k.Dir, at)
		if name = filepath.ToSlash(name); name == "bin" {
			return fs.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		if _, still := wanted[name]; !still {
			gone = append(gone, at)
		}
		return nil
	})
	for _, at := range gone {
		err = errors.Join(err, os.Remove(at))
		for dir := filepath.Dir(at); dir != k.Dir && os.Remove(dir) == nil; { // while it is empty
			dir = filepath.Dir(dir)
		}
	}
	return err
}

// program puts the qbs for sandboxes in bin.
func (k Kit) program() error {
	at, note := filepath.Join(k.Dir, "bin", "qbs"), filepath.Join(k.Dir, "bin", "version")
	known, _ := os.ReadFile(note)
	if _, err := os.Stat(at); err != nil {
		known = nil
	}
	program, name, err := k.Program.Read(string(known))
	if err != nil || program == nil {
		return err
	}
	if now, err := os.ReadFile(at); err != nil || !bytes.Equal(now, program) {
		if err := files.PutProgram(program, at, 0o700, nil); err != nil {
			return err
		}
	}
	return os.WriteFile(note, []byte(name), 0o600)
}

// wanted returns the files that belong in the folder, but for qbs itself.
func (k Kit) wanted() (map[string][]byte, error) {
	wanted, err := k.Usual()
	if err != nil {
		return nil, err
	}
	dirs, err := k.Skills()
	if err != nil {
		return nil, err
	}
	var from []fs.FS
	for _, dir := range dirs {
		from = append(from, os.DirFS(dir))
	}
	for _, skills := range append(from, k.Shipped) {
		entries, err := fs.ReadDir(skills, ".")
		if err != nil {
			continue // it is not there
		}
		for _, entry := range entries {
			name := entry.Name()
			if _, unfit := lanes.Unfit[name]; unfit || strings.HasPrefix(name, ".") || wanted[path.Join(skillsIn, name, "SKILL.md")] != nil {
				continue
			}
			// Stat follows a link, by which a person may have a skill of their own here.
			if info, err := fs.Stat(skills, path.Join(name, "SKILL.md")); err != nil || !info.Mode().IsRegular() {
				continue
			}
			skill, err := fs.Sub(skills, name)
			if err == nil {
				err = take(wanted, skill, path.Join(skillsIn, name), false)
			}
			if err != nil {
				return nil, fmt.Errorf("read the skill %s: %w", name, err)
			}
		}
	}
	claude, codex := os.DirFS(k.Claude), os.DirFS(k.Codex)
	for _, part := range []struct {
		of       fs.FS
		name, to string
	}{{claude, "rules", ".claude/rules"}, {claude, "agents", ".claude/agents"}, {codex, "agents", ".codex/agents"}} {
		if from, err := fs.Sub(part.of, part.name); err == nil {
			if err := take(wanted, from, part.to, true); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("read your %s: %w", part.to, err)
			}
		}
	}
	if own, err := fs.ReadFile(claude, "CLAUDE.md"); err == nil {
		wanted["CLAUDE.md"] = own
	}
	guide := []byte(lanes.Guide())
	wanted[".claude/rules/qbs-sandbox.md"] = guide
	for folder, from := range map[string]fs.FS{".codex": codex, ".opencode": os.DirFS(k.OpenCode)} {
		at := path.Join(folder, inOne)
		if own, err := fs.ReadFile(from, inOne); err == nil {
			wanted[at] = own
		}
		wanted[at] = slices.Concat(wanted[at], []byte("\n\n"), guide)
	}
	return wanted, nil
}

// take adds the files in from to wanted, below the path to. It leaves out hidden ones, which can
// hold a secret, and what no skill needs. Links to files count only where own says that the user
// made them: a skill of somebody else's could have one that leads to a secret.
func take(wanted map[string][]byte, from fs.FS, to string, own bool) error {
	return fs.WalkDir(from, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || entry.IsDir() && (entry.Name() == "node_modules" || entry.Name() == "__pycache__") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err == nil && own && entry.Type()&fs.ModeSymlink != 0 {
			if info, err = fs.Stat(from, name); err != nil {
				return nil // it leads nowhere
			}
		}
		if err != nil || !info.Mode().IsRegular() || info.Size() > mostOfOne {
			return err
		}
		content, err := fs.ReadFile(from, name)
		wanted[path.Join(to, name)] = content
		return err
	})
}

// OwnProgram is this very qbs, on Linux.
type OwnProgram struct{}

// Read implements Program.
func (OwnProgram) Read(string) ([]byte, string, error) {
	at, err := os.Executable()
	if err != nil {
		return nil, "", err
	}
	program, err := os.ReadFile(at)
	return program, "", err
}

// PackedProgram is the qbs for Linux of the same version as this one: the file beside this one
// that the installer puts there or, without it, the one of the release.
type PackedProgram struct {
	Releases shared.Releases
	// Version and Processor are those of this qbs, the second as Go names it.
	Version, Processor string
}

// Read implements Program. It downloads once for each version.
func (p PackedProgram) Read(known string) ([]byte, string, error) {
	at, err := os.Executable()
	if err != nil {
		return nil, "", err
	}
	if program, err := os.ReadFile(filepath.Join(filepath.Dir(at), "qbs-linux-"+p.Version)); err == nil {
		return program, "", nil
	}
	if known == p.Version {
		return nil, "", nil
	}
	if !shared.Released(p.Version) {
		return nil, "", fmt.Errorf("this qbs, %s, is not from a release, and there is no qbs-linux-%s beside it", p.Version, p.Version)
	}
	archive, err := shared.DownloadChecked(p.Releases, p.Version, fmt.Sprintf("qbs_%s_linux_%s.tar.gz", p.Version, p.Processor))
	if err != nil {
		return nil, "", err
	}
	program, err := files.FromTar(archive, "qbs")
	return program, p.Version, err
}
