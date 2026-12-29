package qbs_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	skillfiles "github.com/apourman/qbs/core/skills/data"
	"github.com/apourman/qbs/tools/testkit/browser"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// skillsRow finds the row of the skills, which is not there until qbs has said.
const skillsRow = comeBack + `const skills = () => [...($('#versions')?.closest('section').querySelectorAll('.con') ?? [])].find(c => c.querySelector('b').textContent === 'Skills');
	const says = () => skills() && [...skills().querySelectorAll('small')].map(s => s.textContent).join(' '), marked = label => skills().querySelector('[aria-label="' + label + '"]');
	const fine = 'Version ` + version + `';
`

// synced is a home of the test's own that qbs sync filled.
type synced struct {
	t    *testing.T
	home string
}

// newSynced points everything that qbs sync writes into home.
func newSynced(t *testing.T, home string) synced {
	t.Helper()
	t.Setenv("HOME", home)
	for _, name := range []string{"QBS_HOME", "QBS_SKILL_TARGETS", "CODEX_HOME"} {
		t.Setenv(name, "")
	}
	return synced{t, home}
}

func (s synced) sync(answers string) {
	s.t.Helper()
	var said strings.Builder
	if err := runQbs("", []string{"sync"}, strings.NewReader(answers), &said, &said); err != nil {
		s.t.Errorf("qbs sync: %v: %s", err, said.String())
	}
}

func (s synced) add(path, text string) {
	s.t.Helper()
	file, err := os.OpenFile(filepath.Join(s.home, path), os.O_APPEND|os.O_WRONLY, 0)
	if err == nil {
		_, err = file.WriteString(text)
		file.Close()
	}
	if err != nil {
		s.t.Error(err)
	}
}

func (s synced) remove(path string) {
	s.t.Helper()
	if err := os.RemoveAll(filepath.Join(s.home, path)); err != nil {
		s.t.Error(err)
	}
}

// earlier makes every copy of skill one that another release of qbs installed.
func (s synced) earlier(skill string) {
	s.t.Helper()
	for _, dir := range []string{".qbs/skills", ".agents/skills", ".claude/skills", ".config/opencode/skills"} {
		s.add(filepath.Join(dir, skill, "SKILL.md"), "As it was.\n")
		if err := (skillfiles.Store{}).Record(filepath.Join(s.home, dir), skill); err != nil {
			s.t.Error(err)
		}
	}
}

// files is every file below home that qbs sync writes, with what is in it and when it changed.
func (s synced) files() map[string]string {
	s.t.Helper()
	found := map[string]string{}
	for _, dir := range []string{".qbs", ".agents", ".claude", ".codex", ".config/opencode"} {
		err := filepath.WalkDir(filepath.Join(s.home, dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			found[path] = info.ModTime().String()
			if info.Mode().IsRegular() {
				data, err := os.ReadFile(path)
				found[path] += string(data)
				return err
			}
			return nil
		})
		if err != nil {
			s.t.Error(err)
		}
	}
	return found
}

func TestTheSkillsRowFollowsWhatQbsSyncInstalled(t *testing.T) {
	wrong := browser.Play(t, skillsRow+`
		await until('the row', () => says() === 'Not installed');
		check('not installed has no triangle', marked('Not installed').querySelector('.ring') && !skills().querySelector('.tri') && !skills().querySelector('button'));
		check('and no complaint: ' + line(), line() === fine);

		const current = async (why, notes = '') => {
			await fetch('/test/sync');
			comeBack();
			await until(why, () => says() === 'Current' + notes && line() === fine);
			check(why + ' has a tick', marked('Ready').querySelector('svg') && !skills().querySelector('button'));
		};
		const older = async (path, notes = '') => {
			await fetch('/test/' + path);
			comeBack();
			await until(path, () => says() === 'Older than qbs' + notes && line() === 'Update unfinished');
			check(path + ' has a triangle and the command', marked('Needs attention').querySelector('.tri') && skills().querySelector('code').textContent === 'qbs sync' && skills().querySelector('button').dataset.copy === 'qbs sync');
		};
		await current('the first sync');
		for (const path of ['earlier', 'missing', 'agent', 'instructions', 'rules']) {
			await older(path);
			await current('a sync after ' + path);
		}

		const mine = ' ponytail was not updated because you changed it.';
		await fetch('/test/change');
		comeBack();
		await until('a changed skill', () => says() === 'Current' + mine);
		check('is no reason for a warning: ' + line(), line() === fine && marked('Ready'));
		await older('earlier', mine);
		await current('a sync that keeps it', mine);

		await fetch('/test/import');
		comeBack();
		await until('one the user imported is theirs', () => says() === 'Current' && line() === fine);

		await older('earlier');
		await fetch('/test/update');
		comeBack();
		await until('the installed qbs comes first', () => line().startsWith('99.1.0 is installed. '));
		check('which may be the one the skills came from: ' + says(), !skills());`, func() http.Handler {
		c := newComputer(t)
		offline(t)
		s := newSynced(t, c.Path("."))
		qbs := install(t, version)
		mine := filepath.Join(t.TempDir(), "ponytail")
		if err := os.Mkdir(mine, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(mine, "SKILL.md"), []byte("---\nname: ponytail\n---\nMine.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		h := page(t, qbs.bin, c.Path("repos"))
		for path, do := range map[string]func(){
			"sync":         func() { s.sync("") },
			"earlier":      func() { s.earlier("wizard") },
			"missing":      func() { s.remove(".claude/skills/wizard") },
			"agent":        func() { s.add(".codex/agents/explorer.toml", "# As it was.\n") },
			"instructions": func() { s.remove(".codex/AGENTS.md") },
			"rules":        func() { s.add(".claude/rules/qbs.md", "As it was.\n") },
			"change":       func() { s.add(".claude/skills/ponytail/SKILL.md", "My own line.\n") },
			"import": func() {
				var said strings.Builder
				if err := runQbs("", []string{"skills", "import", mine, "--force"}, nil, &said, &said); err != nil {
					t.Errorf("qbs skills import: %v: %s", err, said.String())
				}
			},
			"update": func() { qbs.update("99.1.0") },
		} {
			h = does(h, "/test/"+path, do)
		}
		return h
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestLookingAtTheSkillsChangesNoFile(t *testing.T) {
	c := newComputer(t)
	s := newSynced(t, c.Path("."))
	s.sync("")
	s.earlier("wizard")
	s.add(".claude/skills/ponytail/SKILL.md", "My own line.\n")
	// One from before qbs kept fingerprints, which qbs sync would give it.
	s.remove(".agents/skills/tdd/.qbs-fingerprint")
	before := s.files()
	serving := startServing(t, program, c.Path("repos"))
	b := serving.Browser()
	serving.Get(b, serving.Opened)
	if _, said, _ := serving.Get(b, "/api/skills"); strings.TrimSpace(said) != `{"installed":true,"changed":["ponytail"],"command":"qbs sync"}` {
		t.Errorf("it says %s", said)
	}
	if after := s.files(); len(before) < 100 || !maps.Equal(before, after) {
		t.Errorf("a look changed a file: %d before, %d after", len(before), len(after))
	}
}

func TestSlowSkillsHoldNothingElseBack(t *testing.T) {
	wrong := browser.Play(t, skillsRow+`
		await until('the version', () => line() === fine);
		$('#version').click();
		await until('its row', () => row().textContent.startsWith('App'));
		check('the skills are still being read: ' + says(), !skills());
		await fetch('/test/release');
		await until('their row', () => says() === 'Older than qbs' && line() === 'Update unfinished');`, func() http.Handler {
		c := newComputer(t)
		s := newSynced(t, c.Path("."))
		s.sync("")
		// Whoever reads this file waits until another program writes to it.
		slow := filepath.Join(s.home, ".codex", "AGENTS.md")
		s.remove(".codex/AGENTS.md")
		if said, err := exec.Command("mkfifo", slow).CombinedOutput(); err != nil {
			t.Fatalf("mkfifo: %v: %s", err, said)
		}
		return does(page(t, program, c.Path("repos")), "/test/release", func() {
			pipe, err := os.OpenFile(slow, os.O_WRONLY, 0)
			if err == nil {
				err = os.Remove(slow) // the next look finds none, and waits for nobody
				pipe.Close()
			}
			if err != nil {
				t.Error(err)
			}
		})
	})
	if wrong != "" {
		t.Error("wrong:", wrong)
	}
}

func TestUpdateReplacesOnlyQbsAndNamesTheRest(t *testing.T) {
	c := newComputer(t)
	standInWSL(t, "nat")
	standInWindows(t).ownWindow(t).put("an earlier window")
	s := newSynced(t, c.Path("."))
	s.sync("")
	s.earlier("wizard")
	var archive bytes.Buffer
	packed := gzip.NewWriter(&archive)
	files := tar.NewWriter(packed)
	const next = "#!/bin/sh\necho qbs 1.3.0\n"
	if err := files.WriteHeader(&tar.Header{Name: "qbs", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(next))}); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Write([]byte(next)); err != nil {
		t.Fatal(err)
	}
	files.Close()
	packed.Close()
	release := machine.Releases(t, "1.3.0", map[string]string{"qbs_1.3.0_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz": archive.String()})
	release.Files["SHA256SUMS"] = sums(release.Files)
	qbs, before := install(t, version), s.files()

	update := exec.Command(qbs.path, "update", "1.3.0")
	update.Env = environment()
	said, err := update.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, said)
	}
	lines := strings.Split(strings.TrimSpace(string(said)), "\n")
	if last := lines[len(lines)-1]; lines[0] != "updated qbs to 1.3.0" || !strings.Contains(last, "qbs sync") || !strings.Contains(last, "qbs app --icon <folder>") {
		t.Errorf("it says %q", said)
	}
	if now, err := exec.Command(qbs.path, "--version").Output(); err != nil || string(now) != "qbs 1.3.0\n" {
		t.Errorf("qbs --version says %q, %v", now, err)
	}
	if !maps.Equal(before, s.files()) {
		t.Error("it changed more than qbs")
	}
}
