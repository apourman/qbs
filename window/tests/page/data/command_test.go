package data_test

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/window/page/data"
	"github.com/apourman/qbs/window/page/domain"
)

func TestALoginShellReadsThePathsAsTheyAre(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs the shell of a Linux distribution")
	}
	const program, folder = "/opt/my tools/qbs", `/home/me/$HOME "it's" %PATH% ` + "`id`" + ` \ é;& code`
	options, words, _ := strings.Cut(data.Command(domain.Place{Distribution: "Ubuntu", Program: program, Folder: folder}), " -- ")
	if options != "wsl.exe -d Ubuntu --cd ~ --shell-type login" {
		t.Errorf("options %q", options)
	}
	out, err := exec.Command("sh", "-c", "printf '%s\n' "+words).Output()
	if want := program + "\napp\n--address\n" + folder + "\n"; err != nil || string(out) != want {
		t.Errorf("the shell read %q, %v; want %q", out, err, want)
	}
}
