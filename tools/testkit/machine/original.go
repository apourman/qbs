package machine

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Original is a project with everything that bringing it in has to look at: branches, a tag, its
// notes with a link between them, what Claude remembers, unsaved work, a stash, an open worktree,
// what Git leaves out, and settings and hooks that write the file ran when anything runs them.
type Original struct {
	Dir, Ran string
	// Written is when its files and notes were.
	Written time.Time
}

// MakeOriginal makes one in dir, below the home folder home of the user who has it.
func MakeOriginal(t *testing.T, home, dir string) Original {
	t.Helper()
	o := Original{Dir: dir, Ran: dir + "-ran", Written: time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)}
	write := func(at, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(at, o.Written, o.Written); err != nil {
			t.Fatal(err)
		}
	}
	in := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
	write(in("README.md"), "# Lantern\n\nLights up.\n")
	write(in("run.sh"), "#!/bin/sh\necho lit\n")
	write(in("ünï côde.txt"), "one\ntwo\n")
	write(in(".gitattributes"), "*.dat filter=spy\n")
	write(in("level.dat"), "a level\n")
	write(in(".gitignore"), ".env\nnode_modules/\ndata/map/\n.backlog\n.research\n.specs\n.claude/\n")
	Git(t, dir, "init", "-q", "-b", "main")
	Git(t, dir, "add", ".")
	Git(t, dir, "update-index", "--chmod=+x", "run.sh")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(in("run.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	Git(t, dir, "commit", "-q", "-m", "feat: light it")
	Git(t, dir, "tag", "v1")
	Git(t, dir, "branch", "next")
	Git(t, dir, "commit", "-q", "--allow-empty", "-m", "fix: only here")
	Git(t, dir, "branch", "feat/wick")
	Git(t, dir, "worktree", "add", "-q", "--detach", dir+"-tree")
	Git(t, dir+"-tree", "checkout", "-q", "-b", "feat/oil")
	write(filepath.Join(dir+"-tree", "oil.txt"), "not saved\n")

	write(in("README.md"), "# Lantern\n\nStashed.\n")
	Git(t, dir, "stash", "-q")
	write(in("level.dat"), "another level\n")
	write(in("new.txt"), "not saved\n")

	write(in(".env"), "PASSWORD=wick\n")
	write(in("data/map/one.bin"), "\x00\x01\x02")
	write(in("data/map/two.bin"), "")
	write(in("node_modules/a/index.js"), "a")
	write(in(".backlog/items/001-light-it.md"), "---\ntitle: Light it\nkind: feature\nstatus: open\n---\n\nSee [the spec](../../.specs/light/spec.md).\n")
	write(in(".specs/light/spec.md"), "# Light\n")
	write(in(".research/light/oil.md"), "# Oil\n")
	write(filepath.Join(home, ".claude", "projects", claudeName(dir), "memory", "MEMORY.md"), "- [Wick](wick.md)\n")
	write(filepath.Join(home, ".claude", "projects", claudeName(dir), "memory", "wick.md"), "The wick is short.\n")

	write(in(".git/lfs/objects/4d/7a/4d7a"), "a large file")

	spy := "#!/bin/sh\necho \"$0\" >>'" + filepath.ToSlash(o.Ran) + "'\ncat\n"
	for _, hook := range []string{"post-index-change", "reference-transaction", "post-checkout", "pre-push", "pre-auto-gc"} {
		write(in(".git/hooks/"+hook), spy)
	}
	write(in(".git/spy"), spy)
	for _, at := range []string{"spy", "hooks/post-index-change", "hooks/reference-transaction", "hooks/post-checkout", "hooks/pre-push", "hooks/pre-auto-gc"} {
		if err := os.Chmod(in(".git/"+at), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	spying := filepath.ToSlash(in(".git/spy"))
	config, err := os.ReadFile(in(".git/config"))
	if err != nil {
		t.Fatal(err)
	}
	// Written by hand, since Git would run some of them from here on.
	write(in(".git/config"), string(config)+"[core]\n\tfsmonitor = "+spying+"\n\tsshCommand = "+spying+"\n\tpager = "+spying+
		"\n[filter \"spy\"]\n\tclean = "+spying+"\n\tsmudge = "+spying+"\n[diff]\n\texternal = "+spying+"\n[credential]\n\thelper = "+spying+
		"\n[uploadpack]\n\tpackObjectsHook = "+spying+"\n[alias]\n\tstatus = !"+spying+"\n[user]\n\tname = Wick\n[forgejo]\n\tmirror = no\n")
	return o
}

// claudeName is what Claude calls its folder about the project in dir.
func claudeName(dir string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, dir)
}

// Snapshot is all that is in dir: for each path its mode, date and content.
func Snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(at string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Not entry's: a folder of Windows can list an older date than the file has.
		info, err := os.Lstat(at)
		if err != nil {
			return err
		}
		content := ""
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			content, err = os.Readlink(at)
		case info.Mode().IsRegular():
			var data []byte
			data, err = os.ReadFile(at)
			content = fmt.Sprintf("%x", sha256.Sum256(data))
		}
		rel, _ := filepath.Rel(dir, at)
		all[filepath.ToSlash(rel)] = fmt.Sprintf("%v %v %s", info.Mode(), info.ModTime().UTC(), content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}
