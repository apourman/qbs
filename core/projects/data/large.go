package data

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	projects "github.com/apourman/qbs/core/projects/domain"
	shared "github.com/apourman/qbs/core/shared/data"
	names "github.com/apourman/qbs/core/shared/domain"
)

// qbs sends the large files of Git LFS to Forgejo by itself. The user's own Git LFS sends them from a
// hook, which qbs runs none of, and goes where the project's settings and .lfsconfig say. qbs reads
// neither, and goes to no address that the server names: each file has its place below the repository
// that the history goes to.

const (
	// afresh is how long qbs sends without looking whether what answers is still Forgejo.
	afresh = 2 * time.Second
	// stall is how long a server may take nothing of a file before it counts as gone.
	stall = 2 * time.Minute
	// aboutLarge is the type of what is said about large files.
	aboutLarge = "application/vnd.git-lfs+json"
)

// sent are the refs that say what Forgejo was sent. Nobody here knows which tags it has, so all count.
var sent = []string{"--remotes=origin", "--tags"}

// carrier is client for a file of any size, which can take hours.
var carrier = &http.Client{CheckRedirect: client.CheckRedirect}

// errCut is the error of a sending that its user ended.
var errCut = errors.New("Sending it was cut off. qbs goes on with it the next time.")

// stillIn returns what runs Git in dir without running anything of the project's, or going to a server.
func stillIn(ctx context.Context, dir string) func(in io.Reader, out io.Writer, args ...string) error {
	return func(in io.Reader, out io.Writer, args ...string) error {
		return runTo(ctx, in, out, io.Discard, dir, append([]string{"GIT_TERMINAL_PROMPT=0"}, shared.NoServer...), "git", slices.Concat(shared.Still, args)...)
	}
}

// pointersIn counts the files in dir that are only pointers to large files. paths are those that Git
// has there, by their objects.
func pointersIn(dir string, paths map[string][]string) (n int, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	found, err := shared.Pointers(stillIn(ctx, dir), strings.NewReader(strings.Join(slices.Collect(maps.Keys(paths)), "\n")+"\n"))
	for _, one := range found {
		for _, path := range paths[one.Object] {
			// Where the user has Git LFS, the file itself is there.
			at := filepath.Join(dir, filepath.FromSlash(path))
			if info, err := os.Lstat(at); err != nil || !info.Mode().IsRegular() || info.Size() > shared.LongestPointer {
				continue
			}
			if text, err := os.ReadFile(at); err == nil {
				if _, only := shared.ReadPointer(text); only {
					n++
				}
			}
		}
	}
	return n, err
}

// pointsAt returns the large files that the history of refs points at, each once. git runs Git on the
// repository that has it.
func pointsAt(git func(in io.Reader, out io.Writer, args ...string) error, refs []string) ([]names.LargeFile, error) {
	var objects bytes.Buffer
	// Those that are too large for a pointer stay out.
	small := "--filter=blob:limit=" + strconv.Itoa(shared.LongestPointer+1)
	if err := git(nil, &objects, slices.Concat([]string{"rev-list", "--objects", "--no-object-names", small}, refs, []string{"--"})...); err != nil {
		return nil, err
	}
	found, err := shared.Pointers(git, &objects)
	if err != nil {
		return nil, err
	}
	var files []names.LargeFile
	had := map[names.LargeFile]bool{}
	for _, one := range found {
		if !had[one.LargeFile] {
			had[one.LargeFile] = true
			files = append(files, one.LargeFile)
		}
	}
	return files, nil
}

// largeURL is where Forgejo takes what what says about the large files of the repository called name.
func largeURL(login projects.Login, name string, what ...string) string {
	owner, slug, _ := strings.Cut(name, "/")
	return strings.Join(append([]string{direct(login.Address), url.PathEscape(owner), url.PathEscape(slug) + ".git", "info", "lfs", "objects"}, what...), "/")
}

// lacking is a large file that Forgejo does not have, and why it takes none, or "".
type lacking struct {
	names.LargeFile
	why string
}

// lacks returns those of files that the repository called name does not have. It asks as Git LFS does before
// it does what does says: download changes nothing, and with upload Forgejo also gives the repository
// what another one of the user's has.
//
// ponytail: it asks about every file each time. Ten thousand of them take a hundred questions.
func lacks(login projects.Login, name, does string, files []names.LargeFile) ([]lacking, error) {
	type object struct {
		OID     string                     `json:"oid"`
		Size    int64                      `json:"size"`
		Actions map[string]json.RawMessage `json:"actions,omitempty"`
		Error   *struct{ Message string }  `json:"error,omitempty"`
	}
	var missing []lacking
	for some := range slices.Chunk(files, 100) { // as many as Git LFS asks about in one question
		var asked []object
		for _, file := range some {
			asked = append(asked, object{OID: file.SHA256, Size: file.Size})
		}
		data, err := json.Marshal(map[string]any{"operation": does, "transfers": []string{"basic"}, "objects": asked})
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequest("POST", largeURL(login, name, "batch"), bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", aboutLarge)
		req.Header.Set("Content-Type", aboutLarge)
		answer, err := tellLarge(client, login, name, req)
		if err != nil {
			return nil, err
		}
		var said struct{ Objects []object }
		if json.Unmarshal(answer, &said) != nil {
			return nil, notForgejo(login.Address)
		}
		there := map[string]object{}
		for _, one := range said.Objects {
			there[one.OID] = one
		}
		for _, file := range some {
			switch one, known := there[file.SHA256]; {
			case one.Error != nil && does == "upload":
				missing = append(missing, lacking{file, "Forgejo says: " + unsigned(req, login, one.Error.Message) + "."})
			case !known, one.Error != nil, (one.Actions[does] != nil) == (does == "upload"):
				missing = append(missing, lacking{LargeFile: file})
			}
		}
	}
	return missing, nil
}

// tellLarge sends req, signed in as for the history of the repository called name.
func tellLarge(client *http.Client, login projects.Login, name string, req *http.Request) ([]byte, error) {
	owner, _, _ := strings.Cut(name, "/")
	req.SetBasicAuth(owner, login.Token)
	return exchange(client, login, req, "large files")
}

// largeFolder is the project's own folder of large files. root is nil when that is none of qbs's.
type largeFolder struct {
	root *os.Root
	at   string
}

// has reports whether something of the name and size of file is there. What is in it is looked at when
// it is sent.
func (l largeFolder) has(file names.LargeFile) bool {
	if l.root == nil {
		return false
	}
	info, err := l.root.Lstat(shared.LargeAt(l.at, file))
	return err == nil && info.Mode().IsRegular() && info.Size() == file.Size
}

func (l largeFolder) close() {
	if l.root != nil {
		_ = l.root.Close()
	}
}

// look finds the large files that to lacks, of those that the history of refs in dir points at, and
// counts them. It returns those that are in from too. does is as for lacks.
func (f Forgejo) look(dir string, login projects.Login, to projects.Repository, refs []string, does string) (left projects.LargeLeft, here []lacking, from largeFolder, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), sending)
	defer cancel()
	said, err := git(dir, nil, "config", "--null", "--list")
	if err != nil {
		return left, nil, from, err
	}
	rest, way, err := f.partialOf(configIn(said))
	if err != nil {
		return left, nil, from, err
	}
	read := stillIn(ctx, dir)
	if rest.name != "" {
		between, err := standBetween(dir, rest)
		if err != nil {
			return left, nil, from, err
		}
		defer between.drop()
		read = func(in io.Reader, out io.Writer, args ...string) error {
			return between.run(ctx, way, in, out, args...)
		}
	}
	files, err := pointsAt(read, refs)
	if err != nil || len(files) == 0 {
		return left, nil, from, err
	}
	missing, err := lacks(login, to.Name, does, files)
	switch off := errors.Is(err, fs.ErrNotExist); {
	case err == nil:
	case !off && (does == "download" || errors.As(err, new(noReply))):
		return left, nil, from, err
	default:
		why := err.Error()
		if off && f.withoutSSH(login.Address) {
			why = "Forgejo takes them once it has started again. Quit qbs and open it."
		} else if off {
			why = "This Forgejo takes no large files: its setting LFS_START_SERVER is off."
		}
		for _, file := range files {
			missing = append(missing, lacking{file, why})
		}
	}
	if from.root, from.at, err = shared.LargeFolder(func(args ...string) (string, error) { return git(dir, nil, args...) }); err != nil {
		return left, nil, from, err
	}
	for _, file := range missing {
		if from.has(file.LargeFile) {
			here = append(here, file)
			left.Why = cmp.Or(left.Why, file.why)
		}
	}
	left.All, left.Here, left.Away = len(files), len(here), len(missing)-len(here)
	return left, here, from, nil
}

// Left returns the large files that of lacks.
func (f Forgejo) Left(dir string, of projects.Repository) (projects.LargeLeft, error) {
	login, err := f.login()
	if err != nil {
		return projects.LargeLeft{}, err
	}
	left, _, from, err := f.look(dir, login, of, sent, "download")
	from.close()
	return left, err
}

// sendLarge sends the large files that to lacks, of those that the history of refs in dir points at.
// It fails only when Forgejo is gone, or going has it end. A file that Forgejo does not take must not keep
// the history from it.
func (f Forgejo) sendLarge(dir string, login projects.Login, to projects.Repository, refs []string, going func(projects.Sending) bool) (projects.LargeLeft, error) {
	looked := time.Now()
	left, here, from, err := f.look(dir, login, to, refs, "upload")
	defer from.close()
	all := projects.Sending{}
	for _, file := range here {
		if file.why == "" {
			all.Files++
			all.Size += file.Size
		}
	}
	// A server that answers early can leave a part of a file being read.
	var done atomic.Int64
	for _, file := range here {
		if file.why != "" {
			continue
		}
		if time.Since(looked) > afresh {
			if err := f.still(login); err != nil {
				return left, err
			}
			looked = time.Now()
		}
		before := done.Load()
		in, wrong := shared.OpenLarge(from.root, shared.LargeAt(from.at, file.LargeFile), file.LargeFile)
		if wrong != nil { // something else has its name
			left.Here--
			left.Away++
			continue
		}
		wrong = carry(login, to.Name, file.LargeFile, in, func(n int) bool {
			at := all
			at.Sent = done.Add(int64(n))
			return going(at)
		})
		_ = in.Close()
		if errors.As(wrong, new(noReply)) {
			// Is it gone, or does something on the way there take no such file?
			if err := f.still(login); err != nil {
				return left, err
			}
			missing, err := lacks(login, to.Name, "download", []names.LargeFile{file.LargeFile})
			if errors.As(err, new(noReply)) {
				return left, err
			}
			if err == nil && len(missing) == 0 {
				wrong = nil
			}
		}
		if errors.Is(wrong, errCut) {
			return left, wrong
		}
		done.Store(before + file.Size)
		if wrong == nil {
			left.Here--
			continue
		}
		left.Why = cmp.Or(left.Why, wrong.Error())
	}
	return left, err
}

// counted has count hear of each part that is read of a file, and ends when it says no.
type counted struct {
	io.Reader
	count func(n int) bool
}

func (c counted) Read(part []byte) (int, error) {
	n, err := c.Reader.Read(part)
	if !c.count(n) {
		return 0, errCut
	}
	return n, err
}

// carry sends file, which in has, to the repository called name. It gives up when nothing of it is taken
// for a while, or count says so.
func carry(login projects.Login, name string, file names.LargeFile, in io.Reader, count func(n int) bool) error {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	stalled := time.AfterFunc(stall, func() { cancel(context.DeadlineExceeded) })
	defer stalled.Stop()
	req, err := http.NewRequestWithContext(ctx, "PUT", largeURL(login, name, file.SHA256, strconv.FormatInt(file.Size, 10)), counted{in, func(n int) bool {
		stalled.Reset(stall)
		if count(n) {
			return true
		}
		cancel(errCut)
		return false
	}})
	if err != nil {
		return err
	}
	req.ContentLength = file.Size
	req.Header.Set("Accept", aboutLarge)
	req.Header.Set("Content-Type", "application/octet-stream")
	_, err = tellLarge(carrier, login, name, req)
	switch {
	case errors.Is(context.Cause(ctx), errCut):
		return errCut
	case errors.As(err, new(noReply)):
		return noReply(fmt.Sprintf("Forgejo at %s stopped answering while qbs sent it a large file.", login.Address))
	}
	return err
}
