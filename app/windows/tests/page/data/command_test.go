package data_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/app/windows/page/data"
	"github.com/apourman/qbs/app/windows/page/domain"
)

// Every name here has to reach qbs as it is, whichever shell the user logs in to.
var names = []string{
	`my code`,
	`é 日本 ñ`,
	`it's`,
	`'`,
	`''''`,
	`\`,
	`\\\`,
	`\'`,
	`'\`,
	`\\'`,
	`a\'; echo more; '`,
	`a\\'; echo more; \'`,
	`a'; echo more; '`,
	`"; echo more; "`,
	`$HOME ${HOME} $(echo more) (echo more) ` + "`echo more`",
	`a; echo more & echo more | cat > more < more # more`,
	`* ? [a-z] {a,b} ~ ! !! ^ % %PATH% = \n \x41 \é \ `,
	"a\ttab and \x1b an escape",
	"\ufdd0\ufdd1\ufdd2\ufdd3 \uf600\uf6ff\uf8ff", // letters fish keeps for its own use
}

func TestEveryLoginShellReadsThePathsAsTheyAre(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs the shells of a Linux distribution")
	}
	home := t.TempDir() // without the settings of whoever runs this
	for _, shell := range []string{"sh", "bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			path, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s is not installed here, so it was not tried", shell)
			}
			for _, name := range names {
				// A program that says how it was called stands in for qbs.
				program, folder := filepath.Join(t.TempDir(), name), "/home/me/"+name
				if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				options, words, _ := strings.Cut(data.Command(domain.Place{Distribution: "Ubuntu", Program: program, Folder: folder}), " -- ")
				if options != "wsl.exe -d Ubuntu --cd ~ --shell-type login" {
					t.Errorf("options %q", options)
				}
				cmd := exec.Command(path, "-c", words)
				cmd.Dir, cmd.Env = home, []string{"HOME=" + home, "PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
				out, err := cmd.CombinedOutput()
				if want := program + "\napp\n--address\n" + folder + "\n"; err != nil || string(out) != want {
					t.Errorf("%q: read as %q, %v; want %q", name, out, err, want)
				}
			}
		})
	}
}
