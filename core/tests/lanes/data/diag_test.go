package data_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagWhatGitLFSMakesOfIt(t *testing.T) {
	l := newLane(t)
	l.commit(map[string]string{".gitattributes": tracked})
	text := strings.Replace(points("made up"), "size ", "ext-0-a sha256:b\n\nsize 0", 1)
	id := l.start("012-crane", "!run printf '"+strings.ReplaceAll(text, "\n", `\n`)+"' >a.png; { command -v git-lfs; git -c alias.w='!command -v git-lfs' w; git lfs version; } >which.txt 2>&1", allChecked)
	l.run(id)
	t.Logf("%+v", l.bringIn(id).Merged)
	t.Logf("which: %s", l.git(l.project.Code, "show", "next:which.txt"))
	t.Logf("a.png in the history: %s", l.git(l.project.Code, "show", "next:a.png"))
	t.Logf("the pointer of the whole text is %s", points(text))
	holds(t, stored(filepath.Join(l.project.Code, ".git"), text), text)
}
