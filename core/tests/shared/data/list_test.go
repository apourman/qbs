package data_test

import (
	"os"
	"path/filepath"
	"testing"

	files "github.com/apourman/qbs/core/shared/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// Sandboxes of workers come and go beside Forgejo, so one can go while they are listed.
func TestASandboxThatGoesMeanwhileDoesNotHideTheOthers(t *testing.T) {
	for name, c := range map[string]struct {
		gone, fails bool
	}{
		"it was removed":    {gone: true},
		"it is still there": {fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			made := files.Microsandbox{Dir: t.TempDir()}
			bin := filepath.Join(made.Dir, "program", "bin")
			if err := os.MkdirAll(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			// The first list names two; with gone, every later one names only the other.
			seen, again := filepath.Join(made.Dir, "seen"), `both`
			if c.gone {
				again = `one`
			}
			machine.Script(t, filepath.Join(bin, "msb"), `#!/bin/sh
one='[{"name":"other","status":"Running"}]'
both='[{"name":"other","status":"Running"},{"name":"gone","status":"Running"}]'
case $1 in
list) if [ -f '`+filepath.ToSlash(seen)+`' ]; then echo "$`+again+`"; else : >'`+filepath.ToSlash(seen)+`'; echo "$both"; fi ;;
inspect) [ "$4" = gone ] && exit 1; echo '{"config":{"resources":{"memory_mib":1024}}}' ;;
esac
`)
			got, err := made.ListWith(t.Context(), "program")
			if (err != nil) != c.fails || !c.fails && (len(got) != 1 || got[0].Name != "other" || got[0].MemoryMB != 1024) {
				t.Errorf("ListWith: %+v, %v", got, err)
			}
		})
	}
}
