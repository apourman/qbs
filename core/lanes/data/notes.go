package data

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// Notes hands a project's notes to its workers. What a worker does to them can be taken back:
// there is a version of each file before a sandbox starts, or a copy in Spare.
type Notes struct {
	Find lanes.FindNotes
	Keep lanes.KeepNotes
	// Home is the user's own folder, which cards may name as ~.
	Home string
	// Spare has a folder for each sandbox that runs, with the files that are too big for a version.
	Spare string
}

// mostSpare is how much of the disk the spare files of one sandbox may take. It is changed only
// in tests.
var mostSpare int64 = 1 << 30

// folders are the project's notes as the sandbox called name gets them. The backlog can only be
// read, since who can write an item's file can also mark it as done.
func (n Notes) folders(project lanes.Project, name string) (folders []shared.SharedFolder, given lanes.Given, err error) {
	found, err := n.Find.Execute(project.Code)
	if err != nil {
		given.Lacks = append(given.Lacks, "It has no notes, since qbs cannot tell where they are: "+err.Error())
		return nil, given, nil
	}
	if found.Dir == "" {
		return nil, given, nil
	}
	big, err := n.Keep.Execute(project)
	safe := err == nil
	if !safe {
		given.Lacks = append(given.Lacks, "It can only read the notes, since qbs could not keep a version of them first: "+err.Error())
	}
	if err := os.MkdirAll(filepath.Join(n.Spare, name), 0o700); err != nil {
		return nil, given, err
	}
	taken := int64(0)
	for _, kind := range append(slices.Clone(shared.NoteFolders), shared.Memory) {
		at := found.Folders[kind]
		switch {
		case kind == shared.Memory && (!found.Apart || !at.There || filepath.Dir(at.Path) != filepath.Clean(found.Dir)):
			// Claude's own folder for them can belong to two projects.
			continue
		case !at.There && kind == "backlog":
			continue
		case !at.There:
			if err := os.Mkdir(at.Path, 0o755); err != nil {
				given.Lacks = append(given.Lacks, "It has no "+kind+": "+err.Error())
				continue
			}
		}
		here, refusal := n.own(project, found, at.Path)
		folder := shared.SharedFolder{Here: here, Inside: lanes.Notes + "/" + kind}
		if refusal == "" {
			refusal = shared.Sandbox{Name: "a", Folders: []shared.SharedFolder{folder}}.Refusal()
		}
		if refusal != "" {
			given.Lacks = append(given.Lacks, "It has no "+kind+": "+refusal)
			continue
		}
		if kind == "backlog" {
			// The store of the items makes it, and could not inside.
			if err := os.MkdirAll(filepath.Join(here, "items"), 0o755); err != nil {
				return nil, given, err
			}
		} else if safe {
			refusal, err := n.spare(name, kind, here, big, &taken)
			if err != nil {
				return nil, given, err
			}
			if folder.Write = refusal == ""; !folder.Write {
				given.Lacks = append(given.Lacks, "It can only read the "+kind+": "+refusal)
			}
		}
		if kind == shared.Memory && folder.Write {
			given.Memory = folder.Inside
		}
		folders = append(folders, folder)
	}
	return folders, given, nil
}

// own returns the real path of the folder of notes at path, or why it may not be the project's.
// A link can come with the code and lead to another project's notes. So it counts only when the
// card beside its end names this project.
func (n Notes) own(project lanes.Project, found shared.Notes, path string) (here, refusal string) {
	here, err := files.RealPath(path)
	if err != nil {
		return "", err.Error()
	}
	around, home := filepath.Dir(here), project.Code
	if found.Apart {
		home = found.Dir
	}
	if real, err := files.RealPath(home); err == nil && real == around {
		return here, ""
	}
	if card, ok := files.ReadCard(filepath.Join(around, shared.NotesCard), n.Home); ok && files.SameFolder(card.Code, project.Code) {
		return here, ""
	}
	return "", "it is a link to a folder that no card says is this project's"
}

// spare copies the files among big that are in the folder here, with the notes of that kind, or
// says why the worker may not write there: nothing could bring back what it spoils.
func (n Notes) spare(name, kind, here string, big []string, taken *int64) (refusal string, err error) {
	repository := false
	err = filepath.WalkDir(here, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && lanes.Repository(entry.Name()) {
			repository = true
			return fs.SkipAll
		}
		return err
	})
	if err != nil {
		return "", err
	}
	if repository {
		return "there is a Git repository in it.", nil
	}
	root, err := os.OpenRoot(here)
	if err != nil {
		return "", err
	}
	defer root.Close()
	for _, big := range big {
		rest, of := strings.CutPrefix(big, kind+"/")
		if !of {
			continue
		}
		info, err := root.Lstat(filepath.FromSlash(rest))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if *taken += info.Size(); *taken > mostSpare {
			return "there are more big files in it than qbs keeps a copy of meanwhile.", os.RemoveAll(filepath.Join(n.Spare, name, kind))
		}
		from, err := root.Open(filepath.FromSlash(rest))
		if err != nil {
			return "", err
		}
		to := filepath.Join(n.Spare, name, kind, filepath.FromSlash(rest))
		err = errors.Join(os.MkdirAll(filepath.Dir(to), 0o700), copyTo(to, from, info.ModTime()))
		from.Close()
		if err != nil {
			return "", fmt.Errorf("keep a copy of %s: %w", big, err)
		}
	}
	return "", nil
}

func copyTo(path string, from io.Reader, at time.Time) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, from)
	return errors.Join(err, file.Close(), os.Chtimes(path, at, at))
}

// settle ends what the sandbox called name had of the notes: folders, those it was made with.
// What it made that Git would take for a repository gets another name, and a big file that it
// deleted or changed comes back.
func (n Notes) settle(name string, folders []shared.SharedFolder) error {
	spare := filepath.Join(n.Spare, name)
	entries, err := os.ReadDir(spare)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // it was settled, and what came since is not the worker's
	}
	errs := []error{err}
	kept := false
	for _, folder := range writable(folders) {
		errs = append(errs, sweep(folder.Here), bringBack(filepath.Join(spare, path.Base(folder.Inside)), folder.Here))
	}
	for _, entry := range entries {
		kept = kept || !slices.ContainsFunc(writable(folders), func(folder shared.SharedFolder) bool { return path.Base(folder.Inside) == entry.Name() })
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("bring back the big files among the notes, whose copies are in %s: %w", spare, err)
	}
	if kept { // nobody knows any more where these were
		return os.Rename(spare, spare+"-"+time.Now().Format("20060102-150405"))
	}
	return os.RemoveAll(spare)
}

// writable returns those of folders with notes that the sandbox could write.
func writable(folders []shared.SharedFolder) []shared.SharedFolder {
	return slices.DeleteFunc(slices.Clone(folders), func(folder shared.SharedFolder) bool {
		return !folder.Write || path.Dir(folder.Inside) != lanes.Notes
	})
}

// watch sweeps folders again and again until ctx ends.
func (n Notes) watch(ctx context.Context, folders []shared.SharedFolder) {
	for wait := 2 * time.Second; ; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		began := time.Now()
		for _, folder := range writable(folders) {
			_ = sweep(folder.Here) // which happens again
		}
		wait = max(2*time.Second, 10*time.Since(began))
	}
}

// sweep gives everything in dir that Git would take for a repository another name. Its settings
// can name programs, which Git on this computer would run as soon as somebody looks there.
func sweep(dir string) error {
	return filepath.WalkDir(dir, func(at string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // gone meanwhile
			}
			return err
		}
		if at == dir || !lanes.Repository(entry.Name()) {
			return nil
		}
		to := free(filepath.Join(filepath.Dir(at), "was-git"))
		if err := os.Rename(at, to); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if entry.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
}

// free returns path, with a number before its ending when something is there.
func free(path string) string {
	end := filepath.Ext(path)
	for name, i := path, 2; ; i++ {
		if _, err := os.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			return name
		}
		name = fmt.Sprintf("%s %d%s", strings.TrimSuffix(path, end), i, end)
	}
}

// bringBack puts each file in spare back in dir, where it is gone. One that has other content
// now stays, and the earlier one comes beside it.
func bringBack(spare, dir string) error {
	if _, err := os.Stat(spare); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return filepath.WalkDir(spare, func(at string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name, _ := filepath.Rel(spare, at)
		was, err := entry.Info()
		if err != nil {
			return err
		}
		now, err := root.Lstat(name)
		if err == nil && now.Mode().IsRegular() && now.Size() == was.Size() && sameContent(root, name, at) {
			return nil
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err == nil {
			end := filepath.Ext(name)
			name = strings.TrimSuffix(name, end) + " (before a worker changed it)" + end
		}
		if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		from, err := os.Open(at)
		if err != nil {
			return err
		}
		defer from.Close()
		return copyTo(free(filepath.Join(dir, name)), from, was.ModTime())
	})
}

func sameContent(root *os.Root, name, other string) bool {
	one, err := root.Open(name)
	if err != nil {
		return false
	}
	defer one.Close()
	two, err := os.Open(other)
	if err != nil {
		return false
	}
	defer two.Close()
	a, b := make([]byte, 1<<20), make([]byte, 1<<20)
	for {
		n, err := io.ReadFull(one, a)
		m, _ := io.ReadFull(two, b)
		if !bytes.Equal(a[:n], b[:m]) {
			return false
		}
		if err != nil {
			return true
		}
	}
}
