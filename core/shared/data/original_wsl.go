package data

import (
	"archive/tar"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
)

// linux is the Linux called distro in WSL, or the usual one. Its own programs read there: they
// are six times as fast with many small files as Windows is through \\wsl.localhost, which
// also cannot say where a link leads or whether a file may be run.
type linux struct{ distro string }

func (linux) Join(parts ...string) string { return path.Join(parts...) }
func (linux) Dir(name string) string      { return path.Dir(name) }
func (linux) Base(name string) string     { return path.Base(name) }

// word is text as one word of a shell.
func word(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }

// run runs a program there. Its name and arguments go the way of what it reads, since wsl.exe
// changes or refuses some, such as an empty one.
func (l linux) run(out io.Writer, in io.Reader, args ...string) error {
	line := "exec"
	for _, arg := range args {
		if strings.ContainsAny(arg, "\n\x00") {
			return fmt.Errorf("qbs cannot bring in a file with a line break in its name: %q", arg)
		}
		line += " " + word(arg)
	}
	var to []string
	if l.distro != "" {
		to = []string{"--distribution", l.distro}
	}
	cmd := exec.Command("wsl.exe", append(to, "--exec", "sh", "-c", `IFS= read -r line; eval "$line"`)...)
	cmd.Env = append(os.Environ(), "WSL_UTF8=1")
	if in == nil {
		in = strings.NewReader("")
	}
	var said bytes.Buffer // what is wrong with WSL itself, it prints like an answer
	err := speak(cmd, io.MultiWriter(&firstOf{&said, 1 << 12}, out), io.MultiReader(strings.NewReader(line+"\n"), in), args[0])
	switch words := said.String(); {
	case err == nil:
		return nil
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("This computer has no WSL.")
	case strings.Contains(words, "WSL_E_DISTRO_NOT_FOUND"):
		return fmt.Errorf("WSL has no Linux called %s.", l.distro)
	case strings.Contains(words, "Error code: Wsl/"), strings.Contains(words, "wsl.exe --install"):
		return errors.New("WSL does not start: " + strings.Join(strings.Fields(words), " "))
	case strings.Contains(err.Error(), "not found") && exitCode(err) == 127:
		return fmt.Errorf("The Linux in WSL has no %s, which qbs needs to read the project there.", args[0])
	}
	return err
}

func exitCode(err error) int {
	var ended *exec.ExitError
	if errors.As(err, &ended) {
		return ended.ExitCode()
	}
	return -1
}

// firstOf keeps the first bytes that it gets, as many as left says.
type firstOf struct {
	to   *bytes.Buffer
	left int
}

func (f *firstOf) Write(said []byte) (int, error) {
	take := min(len(said), f.left)
	f.left -= take
	f.to.Write(said[:take])
	return len(said), nil
}

// script runs a shell script with args as $1 and on.
func (l linux) script(out io.Writer, in io.Reader, script string, args ...string) error {
	return l.run(out, in, append([]string{"sh", "-c", script, "qbs"}, args...)...)
}

func (l linux) Home() (string, error) {
	var out strings.Builder
	err := l.script(&out, nil, `printf %s "$HOME"`)
	return out.String(), err
}

func (l linux) Real(paths ...string) ([]Real, error) {
	var out strings.Builder
	err := l.script(&out, nil, `for at; do if [ -d "$at" ]; then printf d; elif [ -e "$at" ]; then printf f; else printf '\0'; continue; fi; printf '%s\0' "$(readlink -f -- "$at")"; done`, paths...)
	if err != nil {
		return nil, err
	}
	found := make([]Real, len(paths))
	for i, said := range strings.Split(strings.TrimSuffix(out.String(), "\x00"), "\x00") {
		if i < len(found) && said != "" {
			found[i] = Real{said[1:], said[0] == 'd'}
		}
	}
	return found, nil
}

func (l linux) Read(name string, limit int64) ([]byte, error) {
	var out bytes.Buffer
	const none = 44
	err := l.script(&out, nil, fmt.Sprintf(`[ -e "$1" ] || exit %d; [ -f "$1" ] || { echo "$1 is no ordinary file" >&2; exit 1; }; exec head -c "$2" -- "$1"`, none), name, strconv.FormatInt(limit, 10))
	if exitCode(err) == none {
		return nil, fmt.Errorf("%s: %w", name, fs.ErrNotExist)
	}
	return out.Bytes(), err
}

func (l linux) List(dir string, in, skip []string) ([]Entry, error) {
	// A cd that fails must not have find look elsewhere.
	args := []string{dir}
	for _, start := range in {
		args = append(args, "./"+start)
	}
	if len(in) == 0 {
		args = append(args, ".")
	}
	if len(skip) > 0 {
		args = append(args, "(")
		for i, at := range skip {
			if i > 0 {
				args = append(args, "-o")
			}
			args = append(args, "-path", "./"+literal.Replace(at))
		}
		args = append(args, ")", "-prune", "-o")
	}
	const about = `\t%s\t%T@\t%m\t%p\0%l\0`
	args = append(args, "-type", "d", "(", "!", "-readable", "-o", "!", "-executable", ")", "-printf", "x"+about, "-prune",
		"-o", "(", "-type", "f", "-o", "-type", "d", "-o", "-type", "l", ")", "-printf", "%y"+about)
	var out strings.Builder
	if err := l.script(&out, nil, `cd -- "$1" && shift && exec find "$@"`, args...); err != nil {
		return nil, err
	}
	var list []Entry
	for said := out.String(); said != ""; {
		var about, link string
		about, said, _ = strings.Cut(said, "\x00")
		link, said, _ = strings.Cut(said, "\x00")
		parts := strings.SplitN(about, "\t", 5)
		if len(parts) != 5 {
			return nil, fmt.Errorf("find said %q", about)
		}
		name := strings.TrimPrefix(parts[4], "./")
		if name == "." {
			continue
		}
		size, _ := strconv.ParseInt(parts[1], 10, 64)
		mode, _ := strconv.ParseUint(parts[3], 8, 32)
		list = append(list, Entry{Path: name, Dir: parts[0] != "f" && parts[0] != "l", Closed: parts[0] == "x", Size: size, Changed: seconds(parts[2]), Mode: fs.FileMode(mode).Perm(), Link: link})
	}
	return list, nil
}

// literal takes from a path what find would read as a pattern.
var literal = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)

// seconds reads a date as find prints it, in seconds with a fraction.
func seconds(said string) time.Time {
	whole, part, _ := strings.Cut(said, ".")
	sec, _ := strconv.ParseInt(whole, 10, 64)
	nano, _ := strconv.ParseInt((part + "000000000")[:9], 10, 64)
	return time.Unix(sec, nano)
}

func (l linux) Send(dir string, paths []string, take func(string, io.Reader) error) error {
	if len(paths) == 0 {
		return nil
	}
	var list strings.Builder
	for _, name := range paths {
		list.WriteString("./" + name + "\x00")
	}
	from, to := io.Pipe()
	ended := make(chan error, 1)
	go func() {
		// tar gets the whole list before it says anything: wsl.exe hands on nothing of what a
		// program prints while that does not read what wsl.exe has for it.
		err := l.script(to, strings.NewReader(list.String()), `list=$(mktemp) && trap 'rm -f "$list"' EXIT && cat >"$list" && tar -C "$1" --null --no-recursion --verbatim-files-from -T "$list" --hard-dereference --format=posix -cf -`, dir)
		if exitCode(err) == 1 || exitCode(err) == 2 {
			// Files that changed or went meanwhile, which the next look at them finds.
			err = nil
		}
		to.CloseWithError(cmp.Or(err, io.EOF))
		ended <- err
	}()
	files := tar.NewReader(from)
	for {
		file, err := files.Next()
		if err == io.EOF {
			break
		}
		if err == nil && file.Typeflag == tar.TypeReg {
			err = take(strings.TrimPrefix(file.Name, "./"), files)
		}
		if err != nil {
			from.CloseWithError(err)
			return cmp.Or(<-ended, err)
		}
	}
	_, _ = io.Copy(io.Discard, from)
	return <-ended
}

func (l linux) Git(out io.Writer, in io.Reader, args ...string) error {
	return l.run(out, in, append(append([]string{"env", "-C", "/"}, quiet...), append([]string{"git"}, args...)...)...)
}

func (l linux) Put(files map[string][]byte) (string, func(), error) {
	var packed bytes.Buffer
	pack := tar.NewWriter(&packed)
	for name, content := range files {
		if err := errors.Join(pack.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(content))}), write(pack, content)); err != nil {
			return "", nil, err
		}
	}
	if err := pack.Close(); err != nil {
		return "", nil, err
	}
	var out strings.Builder
	if err := l.script(&out, &packed, `at=$(mktemp -d "${TMPDIR:-/tmp}/qbs-look-XXXXXXXX") && tar -C "$at" -xf - && printf %s "$at"`); err != nil {
		return "", nil, err
	}
	dir := out.String()
	return dir, func() {
		_ = l.script(io.Discard, nil, `case $1 in */qbs-look-*) rm -rf -- "$1";; esac`, dir)
	}, nil
}

func write(to io.Writer, content []byte) error {
	_, err := to.Write(content)
	return err
}
