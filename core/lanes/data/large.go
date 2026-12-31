package data

import (
	"archive/tar"
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// The large files of a project that Git LFS keeps are beside its history, in lfs/objects of its
// .git, each named for what it holds. qbs reads and writes them there by itself: running the
// user's Git LFS would run what the project's settings name, and ask a server.
//
// A worker writes the pointers, so what one says is only what qbs looks for. A file counts when it
// has the size and the contents that the pointer names, wherever it comes from.

// pointer is the text that Git LFS keeps in the history, with what it has to say of the file and without
// the space around it. Git LFS writes one form of it and reads others too: with empty lines, zeros
// before the size, and the lines of extensions anywhere.
var pointer = regexp.MustCompile(strings.ReplaceAll(`^(ext)*version [^\r\n]+[\r\n]+(ext)*oid sha256:([0-9a-f]{64})[\r\n]+(ext)*size \+?0*([1-9][0-9]{0,17})$`, "(ext)", `(?:ext-[^\r\n]+[\r\n]+)`))

const (
	// longestPointer is as much as Git LFS reads of one.
	longestPointer = 1024
	// noFiles is what Git calls the tree without a file.
	noFiles = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
)

// pointed is a large file with its pointer, and the object in the history that holds that.
type pointed struct {
	lanes.LargeFile
	pointer []byte
	object  string
}

// pointers returns the large files that to points at where it differs from from, or all of its when
// from is "". Both are in made.git.
func (c *Code) pointers(ctx context.Context, project lanes.Project, from, to string) ([]pointed, error) {
	out, err := c.in(ctx, project, nil, "diff-tree", "-r", "--no-renames", "-z", cmp.Or(from, noFiles), to)
	if err != nil {
		return nil, err
	}
	// Each file is its modes and objects before and after, then its path.
	paths := map[string][]string{}
	fields := strings.Split(out, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		if about := strings.Fields(fields[i]); len(about) == 5 && strings.HasPrefix(about[1], "100") {
			paths[about[3]] = append(paths[about[3]], fields[i+1])
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	var objects strings.Builder
	for object := range paths {
		objects.WriteString(object + "\n")
	}
	sizes, err := c.in(ctx, project, strings.NewReader(objects.String()), "cat-file", "--batch-check=%(objectname) %(objectsize)")
	if err != nil {
		return nil, err
	}
	var short strings.Builder
	for line := range strings.Lines(sizes) {
		object, size, _ := strings.Cut(strings.TrimSpace(line), " ")
		if n, err := strconv.Atoi(size); err == nil && n <= longestPointer {
			short.WriteString(object + "\n")
		}
	}
	// This may be every small file of a large project, so they are looked at as they come.
	reader, writer := io.Pipe()
	defer reader.Close()
	go func() {
		writer.CloseWithError(gitTo(ctx, "", alone, strings.NewReader(short.String()), writer, "--git-dir", c.made(project), "cat-file", "--batch"))
	}()
	var found []pointed
	for sent := bufio.NewReader(reader); ; {
		head, err := sent.ReadString('\n')
		if errors.Is(err, io.EOF) {
			slices.SortFunc(found, func(a, b pointed) int { return cmp.Compare(a.Path, b.Path) })
			return found, nil
		}
		var object, kind string
		var size int
		if err == nil {
			_, err = fmt.Sscan(head, &object, &kind, &size)
		}
		text := make([]byte, size+1) // a line's end follows it
		if err == nil {
			_, err = io.ReadFull(sent, text)
		}
		if err != nil {
			return nil, err
		}
		if says := pointer.FindSubmatch(bytes.TrimSpace(text[:size])); says != nil {
			large, _ := strconv.ParseInt(string(says[2]), 10, 64)
			for _, path := range paths[object] {
				found = append(found, pointed{lanes.LargeFile{Path: path, SHA256: string(says[1]), Size: large}, text[:size], object})
			}
		}
	}
}

// store is a folder with large files. No link in it leads out of root, which is nil for one that qbs
// does not use.
type store struct {
	root   *os.Root
	folder string
	// had has the answers of has, since one file can be at a great many paths.
	had map[string]bool
}

// stores are the folders that a project's large files can be in: its own in its .git, and that of
// made.git, which has what workers made until it is brought in.
type stores struct{ own, made store }

func (c *Code) stores(ctx context.Context, project lanes.Project) (stores, error) {
	dir, err := c.at(ctx, project.Code, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return stores{}, err
	}
	folder := "lfs"
	// The user can have Git LFS keep them elsewhere, for all projects too. That is none of qbs's.
	if set, err := c.at(ctx, project.Code, "config", "--get", "lfs.storage"); err == nil && set != "" {
		if folder = set; filepath.IsAbs(set) {
			if folder, err = filepath.Rel(dir, set); err != nil {
				folder = ".." // on another disk
			}
		}
	}
	made, err := os.OpenRoot(c.made(project))
	if err != nil {
		return stores{}, err
	}
	both := stores{store{folder: folder, had: map[string]bool{}}, store{made, "lfs", map[string]bool{}}}
	if filepath.IsLocal(folder) {
		both.own.root, err = os.OpenRoot(dir)
	}
	if err != nil {
		both.close()
	}
	return both, err
}

func (s stores) close() {
	for _, one := range []store{s.own, s.made} {
		if one.root != nil {
			_ = one.root.Close()
		}
	}
}

// with returns the one that has file, if one does.
func (s stores) with(file lanes.LargeFile) (store, bool) {
	if s.own.has(file) {
		return s.own, true
	}
	return s.made, s.made.has(file)
}

func (s store) at(file lanes.LargeFile) string {
	return filepath.Join(s.folder, "objects", filepath.FromSlash(file.At()))
}

func key(file lanes.LargeFile) string { return fmt.Sprint(file.SHA256, " ", file.Size) }

// has reports whether file is in s, and is what its pointer says.
func (s store) has(file lanes.LargeFile) bool {
	if s.root == nil {
		return false
	}
	has, known := s.had[key(file)]
	if !known {
		has = is(s.root, s.at(file), file)
		s.had[key(file)] = has
	}
	return has
}

// is reports whether what is at path in root is file.
func is(root *os.Root, path string, file lanes.LargeFile) bool {
	if info, err := root.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Size() != file.Size {
		return false
	}
	in, err := root.Open(path)
	if err != nil {
		return false
	}
	defer in.Close()
	return copyLarge(io.Discard, in, file) == nil
}

// errOther says that something is not the file that a pointer names.
var errOther = errors.New("it is not the file that its pointer names")

// copyLarge copies in to out, no more of it than file has, and fails with errOther when that is not file.
func copyLarge(out io.Writer, in io.Reader, file lanes.LargeFile) error {
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, hash), io.LimitReader(in, file.Size))
	if err == nil && (n != file.Size || hex.EncodeToString(hash.Sum(nil)) != file.SHA256) {
		err = errOther
	}
	return err
}

// save puts what in has into s as file, if it is that. It never takes the place of another.
func (s store) save(file lanes.LargeFile, in io.Reader) error {
	at := s.at(file)
	if _, err := s.root.Lstat(at); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("something else is at %s already: %w", filepath.Join(s.root.Name(), at), cmp.Or(err, fs.ErrExist))
	}
	if err := s.root.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return err
	}
	err := put(s.root, at, 0o644, func(out io.Writer) error { return copyLarge(out, in, file) })
	if err == nil {
		s.had[key(file)] = true
	}
	return err
}

// put has what write writes at path in root, once all of it is there.
func put(root *os.Root, path string, mode fs.FileMode, write func(io.Writer) error) error {
	part := path + ".qbs-" + rand.Text()
	out, err := root.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(part) }()
	if err := errors.Join(write(out), out.Close()); err != nil {
		return err
	}
	return root.Rename(part, path)
}

// Large implements lanes.Code.
func (c *Code) Large(ctx context.Context, project lanes.Project, start, commit string) (here, away []lanes.LargeFile, err error) {
	files, err := c.pointers(ctx, project, "", commit)
	if err != nil || files == nil {
		return nil, nil, err
	}
	known := files
	if start != commit {
		if known, err = c.pointers(ctx, project, "", start); err != nil {
			return nil, nil, err
		}
	}
	both, err := c.stores(ctx, project)
	if err != nil {
		return nil, nil, err
	}
	defer both.close()
	its := keys(known)
	for _, file := range files {
		// A worker can point at a file of the project's that it never had.
		if its[key(file.LargeFile)] && both.own.has(file.LargeFile) || both.made.has(file.LargeFile) {
			here = append(here, file.LargeFile)
		} else {
			away = append(away, file.LargeFile)
		}
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
	}
	return here, away, nil
}

// NewLarge implements lanes.Code.
func (c *Code) NewLarge(ctx context.Context, project lanes.Project, start, made string) ([]lanes.LargeFile, error) {
	files, err := c.pointers(ctx, project, start, made)
	if err != nil || files == nil {
		return nil, err
	}
	known, err := c.pointers(ctx, project, "", start)
	if err != nil {
		return nil, err
	}
	both, err := c.stores(ctx, project)
	if err != nil {
		return nil, err
	}
	defer both.close()
	its := keys(known)
	var wanted []lanes.LargeFile
	for _, file := range files {
		if !its[key(file.LargeFile)] && !both.made.has(file.LargeFile) {
			wanted = append(wanted, file.LargeFile)
		}
	}
	return wanted, nil
}

func keys(files []pointed) map[string]bool {
	all := map[string]bool{}
	for _, file := range files {
		all[key(file.LargeFile)] = true
	}
	return all
}

// read has take read each of files, which are on this computer.
func (c *Code) read(ctx context.Context, project lanes.Project, files []lanes.LargeFile, take func(lanes.LargeFile, io.Reader) error) error {
	both, err := c.stores(ctx, project)
	if err != nil {
		return err
	}
	defer both.close()
	for _, file := range files {
		from, _ := both.with(file)
		in, err := from.root.Open(from.at(file))
		if err == nil {
			err = errors.Join(ctx.Err(), take(file, in), in.Close())
		}
		if err != nil {
			return fmt.Errorf("the large file %q: %w", file.Path, err)
		}
	}
	return nil
}

// PackLarge implements lanes.Code.
//
// ponytail: all of them go in each time, as the history does. A sandbox that is kept has most of them.
func (c *Code) PackLarge(ctx context.Context, project lanes.Project, files []lanes.LargeFile, archive io.Writer) error {
	out, sent := tar.NewWriter(archive), map[string]bool{}
	if err := c.read(ctx, project, files, func(file lanes.LargeFile, in io.Reader) error {
		if sent[file.SHA256] {
			return nil // two files can be the same
		}
		sent[file.SHA256] = true
		if err := out.WriteHeader(&tar.Header{Name: file.At(), Mode: 0o644, Size: file.Size}); err != nil {
			return err
		}
		return copyLarge(out, in, file)
	}); err != nil {
		return err
	}
	return out.Close()
}

// KeepLarge implements lanes.Code. The archive is what a worker's sandbox says, so nothing in it but
// the contents of a file that was asked for is used. What does not come is missed when the work is
// brought in.
func (c *Code) KeepLarge(ctx context.Context, project lanes.Project, files []lanes.LargeFile, archive io.Reader) error {
	both, err := c.stores(ctx, project)
	if err != nil {
		return err
	}
	defer both.close()
	wanted := map[string]lanes.LargeFile{}
	for _, file := range files {
		wanted[key(file)] = file
	}
	var all int64
	for sent := tar.NewReader(archive); ; {
		head, err := sent.Next()
		if errors.Is(err, io.EOF) {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("qbs does not take the large files that the worker made: %w", err)
		}
		asked := key(lanes.LargeFile{SHA256: path.Base(head.Name), Size: head.Size})
		file, ok := wanted[asked]
		if !ok || head.Typeflag != tar.TypeReg {
			continue
		}
		delete(wanted, asked)
		if all += file.Size; all > anything {
			return errors.New("the worker made more than 4 GB of large files, which qbs does not take")
		}
		if err := both.made.save(file, sent); err != nil && !errors.Is(err, errOther) {
			return fmt.Errorf("the large file %q: %w", file.Path, err)
		}
	}
}

// lay puts the large files that a worker made for tree into the project's own store. files are all that
// tree points at and from does not, also those that only the code server has. refusal says why it did not:
// nobody could ever get one that is missing now. made.git has them until drop, since the user's Git LFS
// may delete what no commit of theirs points at.
func (c *Code) lay(ctx context.Context, project lanes.Project, from, tree string) (files []pointed, refusal string, err error) {
	files, err = c.pointers(ctx, project, from, tree)
	if err != nil || files == nil {
		return nil, "", err
	}
	both, err := c.stores(ctx, project)
	if err != nil {
		return nil, "", err
	}
	defer both.close()
	var bring []lanes.LargeFile
	missing := map[string][]string{} // paths, by the object that points at the file
	for _, file := range files {
		if both.own.has(file.LargeFile) {
			continue
		}
		if both.made.has(file.LargeFile) {
			bring = append(bring, file.LargeFile)
		} else {
			missing[file.object] = append(missing[file.object], file.Path)
		}
	}
	if len(missing) > 0 {
		// One that the project had before, under any name, is where it was then.
		if err := gitTo(ctx, "", alone, nil, &lines{each: func(line []byte) {
			object, _, _ := strings.Cut(string(line), " ")
			delete(missing, object)
		}}, "--git-dir", c.made(project), "rev-list", "--objects", from); err != nil {
			return nil, "", err
		}
	}
	if len(missing) > 0 {
		return nil, lanes.MissingRefusal(slices.Sorted(slices.Values(slices.Concat(slices.Collect(maps.Values(missing))...)))), nil
	}
	if bring != nil && both.own.root == nil {
		return nil, lanes.StorageRefusal, nil
	}
	for _, file := range bring {
		if both.own.has(file) {
			continue // it came with another path
		}
		in, err := both.made.root.Open(both.made.at(file))
		if err == nil {
			err = errors.Join(both.own.save(file, in), in.Close())
		}
		if err != nil {
			return nil, "", fmt.Errorf("the large file %q: %w", file.Path, err)
		}
	}
	return files, "", nil
}

// drop deletes files from made.git, which the project has now.
func (c *Code) drop(project lanes.Project, files []pointed) {
	for _, file := range files {
		_ = os.Remove(filepath.Join(c.made(project), store{folder: "lfs"}.at(file.LargeFile)))
	}
}

// fold puts the pointer in the place of each large file in the worktree dir, at the commit was, that
// moving on to commit changes. With every filter off Git would take the file itself for a change of the
// user's. It leaves a file that they did change, and one that only the worktree has. unfold takes all
// of it back.
func (c *Code) fold(ctx context.Context, project lanes.Project, dir, was, commit string) (unfold func() error, err error) {
	var folded []lanes.LargeFile
	files, err := c.pointers(ctx, project, commit, was)
	if err != nil || files == nil {
		return func() error { return nil }, err
	}
	both, err := c.stores(ctx, project)
	if err != nil {
		return nil, err
	}
	defer both.close()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	unfold = func() error {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		return c.read(context.WithoutCancel(ctx), project, folded, func(file lanes.LargeFile, in io.Reader) error {
			return replace(root, file.Path, func(out io.Writer) error { return copyLarge(out, in, file) })
		})
	}
	for _, file := range files {
		if !both.own.has(file.LargeFile) || !is(root, filepath.FromSlash(file.Path), file.LargeFile) {
			continue
		}
		folded = append(folded, file.LargeFile)
		if err := replace(root, file.Path, func(out io.Writer) error { _, err := out.Write(file.pointer); return err }); err != nil {
			return nil, errors.Join(fmt.Errorf("the file %q: %w", file.Path, err), unfold())
		}
	}
	return unfold, nil
}

// replace puts what write writes in the place of the file at path, which goes on being run or not.
func replace(root *os.Root, path string, write func(io.Writer) error) error {
	path = filepath.FromSlash(path)
	info, err := root.Lstat(path)
	if err != nil {
		return err
	}
	return put(root, path, info.Mode().Perm(), write)
}
