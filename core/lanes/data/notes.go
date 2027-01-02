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
	FindNotes lanes.FindNotes
	KeepNotes lanes.KeepNotes
	// Home is the user's own folder, which cards may name as ~.
	Home string
	// Spare has a folder for each sandbox that runs, with the files that are too big for a version.
	Spare string
}

// mostSpare is how much of the disk the spare files of one sandbox may take.
const mostSpare = 1 << 30

// folders are the project's notes as the sandbox called name gets them. The backlog can only be
// read, since who can write an item's file can also mark it as done.
func (n Notes) folders(project lanes.Project, name string) (folders []shared.SharedFolder, given lanes.Given, err error) {
	found, err := n.FindNotes.Execute(project.Code)
	if err != nil {
		given.Lacks = append(given.Lacks, "It has no notes, since qbs cannot tell where they are: "+err.Error())
		return nil, given, nil
	}
	if found.Dir == "" {
		return nil, given, nil
	}
	big, err := n.KeepNotes.Execute(project)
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
			if err := os.Mkdir(at.Path, 0o755); err != nil && !errors.Is(err, fs.ErrExist) { // another worker starts too
				given.Lacks = append(given.Lacks, "It has no "+kind+": "+err.Error())
				continue
			}
		}
		here, refusal := n.own(project, found, kind)
		folder := shared.SharedFolder{Here: here, Inside: lanes.Notes + "/" + kind}
		if refusal == "" {
			refusal = shared.Sandbox{Name: "a", Folders: []shared.SharedFolder{folder}}.Refusal()
		}
		if refusal != "" {
			given.Lacks = append(given.Lacks, "It has no "+kind+": "+refusal)
			continue
		}
		if kind == "backlog" {
			given.Backlog = true
			// The store of the items makes it, and could not inside.
			if err := os.MkdirAll(filepath.Join(here, "items"), 0o755); err != nil {
				return nil, given, err
			}
		} else if safe {
			refusal := n.spare(name, kind, here, big, &taken)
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

// own returns the real path of the folder with that kind of notes, or why it may not be the
// project's. A link can come with the code. It could lead to another project's notes, so it counts
// only when the card beside its end names this project, or to another folder of this one's, such as
// one with hooks or the backlog, so it counts only under its own name.
func (n Notes) own(project lanes.Project, found shared.Notes, kind string) (here, refusal string) {
	here, err := files.RealPath(found.Folders[kind].Path)
	if err != nil {
		return "", err.Error()
	}
	if !strings.EqualFold(strings.TrimPrefix(filepath.Base(here), "."), kind) {
		return "", "it is a link to a folder of another name"
	}
	around, home := filepath.Dir(here), project.Code
	if found.Apart {
		home = found.Dir
	}
	if real, err := files.RealPath(home); err == nil && real == around && strings.EqualFold(filepath.Base(here), filepath.Base(found.Folders[kind].Path)) {
		return here, ""
	}
	if card, ok := files.ReadCard(filepath.Join(around, shared.NotesCard), n.Home); ok && files.SameFolder(card.Code, project.Code) {
		return here, ""
	}
	return "", "it is a link to a folder that no card says is this project's"
}

// spare copies the files in the folder here that have no version, those among big and what
// versions leave out, or says why the worker may not write there: nothing could bring back what
// it spoils.
func (n Notes) spare(name, kind, here string, big []string, taken *int64) (refusal string) {
	root, err := os.OpenRoot(here)
	if err != nil {
		return err.Error()
	}
	defer root.Close()
	var unkept []string
	repository := false
	err = fs.WalkDir(root.FS(), ".", func(file string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case file == ".":
		case lanes.Repository(entry.Name()):
			repository = true
			return fs.SkipAll
		case entry.Type().IsRegular() && (slices.Contains(big, kind+"/"+file) || slices.ContainsFunc(strings.Split(file, "/"), func(part string) bool { return !shared.Keepable(part) })):
			unkept = append(unkept, file)
		}
		return nil
	})
	if repository {
		return "there is a Git repository in it."
	}
	for _, file := range unkept {
		if err != nil {
			break
		}
		file = filepath.FromSlash(file)
		var info fs.FileInfo
		if info, err = root.Lstat(file); err != nil {
			break
		}
		if *taken += info.Size(); *taken > mostSpare {
			_ = os.RemoveAll(filepath.Join(n.Spare, name, kind)) // only a worker that may write needs them
			return "there are more big files in it than qbs keeps a copy of meanwhile."
		}
		to := filepath.Join(n.Spare, name, kind, file)
		if err = os.MkdirAll(filepath.Dir(to), 0o700); err == nil {
			err = copyFile(root, file, func() (*os.File, error) { return os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) })
		}
	}
	if err != nil {
		_ = os.RemoveAll(filepath.Join(n.Spare, name, kind))
		return "qbs could not keep a copy of all that is in it: " + err.Error()
	}
	return ""
}

// copyFile copies the file at name in from to the one that to makes.
func copyFile(from *os.Root, name string, to func() (*os.File, error)) error {
	source, err := from.Open(name)
	if err != nil {
		return err
	}
	defer source.Close()
	file, err := to()
	if err != nil {
		return err
	}
	_, err = io.Copy(file, source)
	return errors.Join(err, file.Close())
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
		sweep(folder.Here)
		errs = append(errs, bringBack(filepath.Join(spare, path.Base(folder.Inside)), folder.Here))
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
	const often, seldom = 2 * time.Second, 20 * time.Second
	for wait := often; ; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		began := time.Now()
		for _, folder := range writable(folders) {
			sweep(folder.Here)
		}
		// Among very many files a look takes long, and must not take all of the computer.
		wait = min(max(often, 5*time.Since(began)), seldom)
	}
}

// sweep gives everything in dir that Git would take for a repository another name. Its settings
// can name programs, which Git on this computer would run as soon as somebody looks there. What
// cannot be looked at, such as a path that is too long, is passed over: Git does not get there either.
func sweep(dir string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer root.Close()
	sweepIn(root, dir, dir)
}

// sweepIn does so in the folder at, which is dir or in it, and root is dir. It does not walk
// root.FS(), which passes over every name that is not in UTF-8. Git does not.
func sweepIn(root *os.Root, dir, at string) {
	_ = filepath.WalkDir(at, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == at || !lanes.Repository(entry.Name()) {
			return nil
		}
		name, _ := filepath.Rel(dir, path)
		to, err := free(root, filepath.Join(filepath.Dir(name), "was-git"))
		if err == nil {
			err = root.Rename(name, to)
		}
		if !entry.IsDir() {
			return nil
		}
		if err == nil { // by its new name it would still do as a repository of its own
			sweepIn(root, dir, filepath.Join(dir, to))
		}
		return fs.SkipDir
	})
}

// free returns path, with a number before its ending when something is there.
func free(root *os.Root, path string) (string, error) {
	end := filepath.Ext(path)
	for name, i := path, 2; ; i++ {
		if _, err := root.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			return name, nil
		} else if err != nil {
			return "", err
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
	copies, err := os.OpenRoot(spare)
	if err != nil {
		return err
	}
	defer copies.Close()
	return fs.WalkDir(copies.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name = filepath.FromSlash(name)
		if sameContent(root, name, copies, name) {
			return nil
		}
		to := name
		if _, err := root.Lstat(name); err == nil {
			end := filepath.Ext(name)
			to = strings.TrimSuffix(name, end) + " (before a worker changed it)" + end
			if sameContent(root, to, copies, name) {
				return nil // another worker had it too
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := root.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if to, err = free(root, to); err != nil {
			return err
		}
		return copyFile(copies, name, func() (*os.File, error) { return root.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) })
	})
}

// sameContent reports whether both are ordinary files that say the same.
func sameContent(root *os.Root, name string, others *os.Root, other string) bool {
	info, err := root.Lstat(name)
	was, failed := others.Lstat(other)
	if err != nil || failed != nil || !info.Mode().IsRegular() || info.Size() != was.Size() {
		return false
	}
	one, err := root.Open(name)
	if err != nil {
		return false
	}
	defer one.Close()
	two, err := others.Open(other)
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
