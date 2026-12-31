package data

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// The large files of a project that Git LFS keeps are beside its history, in lfs/objects of its
// .git, each named for what it holds. qbs reads them there by itself: running the user's Git LFS
// would run what the project's settings name, and ask a server.
//
// Anyone who changes the project writes the pointers, so what one says is only what qbs looks for. A
// file counts when it has the size and the contents that the pointer names, wherever it comes from.

// pointer is the text that Git LFS keeps in the history, with what it has to say of the file and without
// the space around it. Git LFS writes one form of it and reads others too: with empty lines, zeros
// before the size, and the lines of extensions anywhere.
var pointer = regexp.MustCompile(strings.ReplaceAll(`^(ext)*version [^\r\n]+[\r\n]+(ext)*oid sha256:([0-9a-f]{64})[\r\n]+(ext)*size \+?0*([1-9][0-9]{0,18})$`, "(ext)", `(?:ext-[^\r\n]+[\r\n]+)`))

// LongestPointer is as much as Git LFS reads of one.
const LongestPointer = 1024

// Pointer is a large file, without its path, with the text that points at it and the object in the history
// that holds that.
type Pointer struct {
	shared.LargeFile
	Text   []byte
	Object string
}

// ReadPointer returns the large file that text points at, if it points at one.
func ReadPointer(text []byte) (file shared.LargeFile, ok bool) {
	says := pointer.FindSubmatch(bytes.TrimSpace(text))
	if says == nil {
		return file, false
	}
	size, err := strconv.ParseInt(string(says[2]), 10, 64)
	return shared.LargeFile{SHA256: string(says[1]), Size: size}, err == nil
}

// Pointers returns those of objects, one on each line, that point at large files. git runs Git on the
// repository that has them.
func Pointers(git func(in io.Reader, out io.Writer, args ...string) error, objects io.Reader) ([]Pointer, error) {
	var sizes, short bytes.Buffer
	if err := git(objects, &sizes, "cat-file", "--batch-check=%(objecttype) %(objectname) %(objectsize)"); err != nil {
		return nil, err
	}
	for line := range strings.Lines(sizes.String()) {
		about := strings.Fields(line)
		if len(about) != 3 || about[0] != "blob" {
			continue
		}
		if size, err := strconv.Atoi(about[2]); err == nil && size <= LongestPointer {
			short.WriteString(about[1] + "\n")
		}
	}
	if short.Len() == 0 {
		return nil, nil
	}
	// This may be every small file of a large project, so they are looked at as they come.
	reader, writer := io.Pipe()
	defer reader.Close()
	go func() { writer.CloseWithError(git(&short, writer, "cat-file", "--batch")) }()
	var found []Pointer
	for sent := bufio.NewReader(reader); ; {
		head, err := sent.ReadString('\n')
		if errors.Is(err, io.EOF) {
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
		if file, ok := ReadPointer(text[:size]); ok {
			found = append(found, Pointer{file, text[:size], object})
		}
	}
}

// LargeFolder opens the .git of a project, in which git runs, and returns where in it Git LFS keeps
// the project's large files. No link in it leads out of root, which is nil when the user has Git LFS
// keep them elsewhere, for all projects too. That is none of qbs's.
func LargeFolder(git func(args ...string) (string, error)) (root *os.Root, folder string, err error) {
	dir, err := git("rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, "", err
	}
	folder = "lfs"
	if set, err := git("config", "--get", "lfs.storage"); err == nil && set != "" {
		if folder = set; filepath.IsAbs(set) {
			if folder, err = filepath.Rel(dir, set); err != nil {
				folder = ".." // on another disk
			}
		}
	}
	if !filepath.IsLocal(folder) {
		return nil, folder, nil
	}
	root, err = os.OpenRoot(dir)
	return root, folder, err
}

// LargeAt is where file is below folder, in which Git LFS keeps large files.
func LargeAt(folder string, file shared.LargeFile) string {
	return filepath.Join(folder, "objects", filepath.FromSlash(file.At()))
}

// ErrOther says that something is not the file that a pointer names.
var ErrOther = errors.New("it is not the file that its pointer names")

// OpenLarge returns what is at path in root, once it was read and is file.
func OpenLarge(root *os.Root, path string, file shared.LargeFile) (*os.File, error) {
	if info, err := root.Lstat(path); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() || info.Size() != file.Size {
		return nil, ErrOther
	}
	in, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	if err = CopyLarge(io.Discard, in, file); err == nil {
		_, err = in.Seek(0, io.SeekStart)
	}
	if err != nil {
		return nil, errors.Join(err, in.Close())
	}
	return in, nil
}

// CopyLarge copies in to out, no more of it than file has, and fails with ErrOther when that is not file.
func CopyLarge(out io.Writer, in io.Reader, file shared.LargeFile) error {
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, hash), io.LimitReader(in, file.Size))
	if err == nil && (n != file.Size || hex.EncodeToString(hash.Sum(nil)) != file.SHA256) {
		err = ErrOther
	}
	return err
}
