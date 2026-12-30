package qbs_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// newest is the release that comes after version, and what it alone ships is marked so.
const (
	newest = "1.3.0"
	mark   = "Only in the newest."
)

// newestProgram returns a real qbs of release newest, whose wizard skill, agents and shared
// instructions are others than those of program.
var newestProgram = sync.OnceValues(func() ([]byte, error) {
	replace := map[string]string{}
	for path, change := range map[string]func(string) string{
		".agents/skills/wizard/SKILL.md":                          func(s string) string { return s + "\n" + mark + "\n" },
		"core/workspace/data/templates/canonical/instructions.md": func(s string) string { return s + "\n" + mark + "\n" },
		"core/agents/data/definitions.yaml": func(s string) string {
			return strings.ReplaceAll(s, "\n    description: ", "\n    description: "+mark+" ")
		},
	} {
		path = filepath.Join(source, "..", "..", "..", "..", filepath.FromSlash(path))
		file, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		changed, err := os.CreateTemp(temp, "changed-")
		if err != nil {
			return nil, err
		}
		if _, err := changed.WriteString(change(string(file))); err != nil {
			return nil, err
		}
		if err := changed.Close(); err != nil {
			return nil, err
		}
		replace[path] = changed.Name()
	}
	built, err := build(newest, usual.url, taken, replace)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(built)
})

// publish makes GitHub hold only release version, with program as its qbs.
func publish(t *testing.T, version string, program []byte) *machine.Release {
	t.Helper()
	var archive bytes.Buffer
	ends := ".tar.gz"
	if runtime.GOOS == "windows" {
		ends = ".zip"
		files := zip.NewWriter(&archive)
		file, err := files.Create("qbs.exe")
		if err == nil {
			_, err = file.Write(program)
		}
		if err := errors.Join(err, files.Close()); err != nil {
			t.Fatal(err)
		}
	} else {
		packed := gzip.NewWriter(&archive)
		files := tar.NewWriter(packed)
		if err := files.WriteHeader(&tar.Header{Name: "qbs", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(program))}); err != nil {
			t.Fatal(err)
		}
		if _, err := files.Write(program); err != nil {
			t.Fatal(err)
		}
		files.Close()
		packed.Close()
	}
	release := machine.Releases(t, version, map[string]string{"qbs_" + version + "_" + runtime.GOOS + "_" + runtime.GOARCH + ends: archive.String()})
	release.Files["SHA256SUMS"] = sums(release.Files)
	return release
}

func publishNewest(t *testing.T) *machine.Release {
	t.Helper()
	program, err := newestProgram()
	if err != nil {
		t.Fatal(err)
	}
	return publish(t, newest, program)
}

// holdWindow adds the window of release version to release, and returns its file's name
// and what is in it.
func holdWindow(release *machine.Release, version string) (name, window string) {
	name, window = "qbs-window_"+version+"_windows_"+runtime.GOARCH+".exe", "the window of "+version
	delete(release.Files, "SHA256SUMS")
	release.Files[name] = window
	release.Files["SHA256SUMS"] = sums(release.Files)
	return name, window
}

// holds checks what is in the window's place.
func (w ownWindow) holds(want string) {
	w.t.Helper()
	if program, err := os.ReadFile(w.exe); err != nil || string(program) != want {
		w.t.Errorf("the window is %q, %v, want %q", program, err, want)
	}
}

// rowsAreCurrent starts the qbs that is there, as a click on the icon does, and checks
// that its page says "Current" for every part of release version, with changed named as a
// skill that stays as the user left it.
func (i installed) rowsAreCurrent(folder, version, changed string) {
	i.t.Helper()
	serving, _, err := startQbs(i.bin, folder, 1, "app", folder)
	if err != nil {
		i.t.Fatal(err)
	}
	serving.T = i.t
	defer serving.stop(i.t)
	b := serving.Browser()
	serving.Get(b, serving.Opened)
	_, versions, _ := serving.Get(b, "/api/versions")
	if want := `{"version":"` + version + `","released":true,"installed":"","inTerminal":true,"window":{"installed":true,"version":"` + version + `","command":""}}`; strings.TrimSpace(versions) != want {
		i.t.Errorf("the App and Windows window rows: %s, want %s", versions, want)
	}
	_, skills, _ := serving.Get(b, "/api/skills")
	if want := `{"installed":true,"changed":["` + changed + `"],"command":""}`; strings.TrimSpace(skills) != want {
		i.t.Errorf("the Skills row: %s, want %s", skills, want)
	}
}

// run returns what the qbs that is there says, on both outputs, and whether it failed.
func (i installed) run(args ...string) (string, error) {
	i.t.Helper()
	cmd := exec.Command(i.path, args...)
	cmd.Env = environment()
	said, err := cmd.CombinedOutput()
	return string(said), err
}

// is checks which release is there.
func (i installed) is(version string) {
	i.t.Helper()
	if said, err := i.run("--version"); err != nil || said != "qbs "+version+"\n" {
		i.t.Errorf("qbs --version says %q, %v, want %s", said, err, version)
	}
}

// marked checks which of paths below the home are those of the newest release.
func (s synced) marked(want bool, paths ...string) {
	s.t.Helper()
	for _, path := range paths {
		text, err := os.ReadFile(filepath.Join(s.home, path))
		if err != nil || strings.Contains(string(text), mark) != want {
			s.t.Errorf("%s is that of the newest release: %v, %v; want %v", path, !want, err, want)
		}
	}
}

var (
	wizards = []string{".qbs/skills/wizard/SKILL.md", ".agents/skills/wizard/SKILL.md", ".claude/skills/wizard/SKILL.md", ".config/opencode/skills/wizard/SKILL.md"}
	others  = []string{".codex/agents/explorer.toml", ".claude/agents/explorer.md", ".config/opencode/agents/explorer.md", ".claude/rules/qbs.md", ".codex/AGENTS.md", ".config/opencode/AGENTS.md"}
)

func TestOneUpdateBringsEveryPartToTheNewestRelease(t *testing.T) {
	c := newComputer(t)
	qbs := install(t, version)
	own := qbs.window(t)
	own.put("an earlier window")
	s := newSynced(t, c.Path("."))
	s.sync("")
	const ponytail = ".claude/skills/ponytail/SKILL.md"
	s.add(ponytail, "My own line.\n")
	release := publishNewest(t)
	_, window := holdWindow(release, newest)
	s.marked(false, append(wizards, others...)...)

	const kept = ". ponytail was not updated because you changed it. qbs sync asks before it replaces what you changed\n"
	said, err := qbs.run("update")
	if want := "updated qbs to 1.3.0\nupdated the Windows window\nupdated the skills" + kept + "updated the agents\nupdated the shared instructions\n"; err != nil || said != want {
		t.Errorf("it says %q, %v, want %q", said, err, want)
	}
	qbs.is(newest)
	own.holds(window)
	if own.windows != nil {
		if icons := own.windows.icons(t); len(icons) != 0 {
			t.Errorf("it changed the Start menu's icon to start %q", icons)
		}
	}
	s.marked(true, append(wizards, others...)...)
	if text, err := os.ReadFile(filepath.Join(s.home, ponytail)); err != nil || !strings.HasSuffix(string(text), "My own line.\n") {
		t.Errorf("the changed skill is gone: %v", err)
	}

	release.Files = nil // a download fails from here on
	before := s.files()
	said, err = qbs.run("update")
	current := "qbs 1.3.0 is the latest version already\nthe Windows window was up to date\nthe skills were up to date" + kept + "the agents were up to date\nthe shared instructions were up to date\n"
	if want := current; err != nil || said != want {
		t.Errorf("a second time it says %q, %v, want %q", said, err, want)
	}
	if !maps.Equal(before, s.files()) {
		t.Error("a second time changed a file")
	}
	if said, err := qbs.run("update", newest); err == nil {
		t.Errorf("a version that is named is not installed again: %q", said)
	}
	qbs.rowsAreCurrent(c.Path("repos"), newest, "ponytail")

	// A newer window, as another Ubuntu put there, stays.
	own.put("another Ubuntu's")
	own.note("99.0.0")
	if said, err := qbs.run("update"); err != nil || said != current {
		t.Errorf("with a newer window it says %q, %v, want %q", said, err, current)
	}
	own.holds("another Ubuntu's")
}

func TestUpdateFinishesTheNextTimeWhenTheWindowsDownloadFailed(t *testing.T) {
	for why, spoil := range map[string]func(release *machine.Release, name string){
		"GitHub returned 404": func(release *machine.Release, name string) { delete(release.Files, name) },
		"checksum mismatch":   func(release *machine.Release, name string) { release.Files[name] = "not what is listed" },
	} {
		t.Run(why, func(t *testing.T) {
			c := newComputer(t)
			qbs := install(t, version)
			own := qbs.window(t)
			own.put("an earlier window")
			s := newSynced(t, c.Path("."))
			s.sync("")
			release := publishNewest(t)
			name, window := holdWindow(release, newest)
			spoil(release, name)

			said, err := qbs.run("update")
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 3 || !strings.HasPrefix(said, "updated qbs to 1.3.0\ncould not update the Windows window: ") || !strings.Contains(said, why) ||
				!strings.HasSuffix(said, "\nupdated the skills\nupdated the agents\nupdated the shared instructions\nqbs: not everything is updated; run qbs update again to finish\n") {
				t.Errorf("it says %q, %v", said, err)
			}
			own.holds("an earlier window")
			s.marked(true, append(wizards, others...)...)

			holdWindow(release, newest)
			if said, err := qbs.run("update"); err != nil || said != "qbs 1.3.0 is the latest version already\nupdated the Windows window\nthe skills were up to date\nthe agents were up to date\nthe shared instructions were up to date\n" {
				t.Errorf("a second time it says %q, %v", said, err)
			}
			own.holds(window)
		})
	}
}

// An update leaves alone every copy that the user changed, those of a skill they imported too,
// which qbs sync put in the tools' folders, and names each skill once.
func TestUpdateNamesTheChangedCopiesOfImportedSkills(t *testing.T) {
	c := newComputer(t)
	s := newSynced(t, c.Path("."))
	s.sync("")
	publishNewest(t)
	qbs := install(t, version)
	source := t.TempDir()
	skill := func(dir, name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "SKILL.md"), []byte("---\nname: "+name+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// tdd is the name of a skill that qbs ships.
	for _, name := range []string{"mine", "notes", "tdd"} {
		skill(source, name)
	}
	if said, err := qbs.run("skills", "import", source, "--force"); err != nil {
		t.Fatalf("qbs skills import: %v: %s", err, said)
	}
	// One that the user put in a tool's folder themself, which qbs never installed.
	skill(filepath.Join(s.home, ".claude/skills"), "by-hand")
	changed := []string{".agents/skills/mine/SKILL.md", ".claude/skills/mine/SKILL.md", ".claude/skills/tdd/SKILL.md"}
	// The imported skill in the catalog is the user's own, so a change there is not named.
	for _, path := range append(changed, ".qbs/skills/notes/SKILL.md", ".claude/skills/by-hand/SKILL.md") {
		s.add(path, "My own line.\n")
	}

	const kept = ". tdd was not updated because you changed it. mine was not updated because you changed it. qbs sync asks before it replaces what you changed\n"
	const rest = "the agents were up to date\nthe shared instructions were up to date\n"
	said, err := qbs.run("update")
	if want := "updated qbs to 1.3.0\nupdated the skills" + kept + "updated the agents\nupdated the shared instructions\n"; err != nil || said != want {
		t.Errorf("it says %q, %v, want %q", said, err, want)
	}
	said, err = qbs.run("update")
	if want := "qbs 1.3.0 is the latest version already\nthe skills were up to date" + kept + rest; err != nil || said != want {
		t.Errorf("a second time it says %q, %v, want %q", said, err, want)
	}
	for _, path := range changed {
		if text, err := os.ReadFile(filepath.Join(s.home, path)); err != nil || !strings.HasSuffix(string(text), "My own line.\n") {
			t.Errorf("the change in %s is gone: %v", path, err)
		}
	}
}

func TestUpdateFinishesTheNextTimeWhenThePartFailed(t *testing.T) {
	c := newComputer(t)
	s := newSynced(t, c.Path("."))
	s.sync("")
	release, qbs := publishNewest(t), install(t, version)
	// A file where a skill goes, which qbs leaves alone.
	const inTheWay = ".claude/skills/wizard"
	s.remove(inTheWay)
	if err := os.WriteFile(filepath.Join(s.home, inTheWay), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	said, err := qbs.run("update")
	if err == nil || !strings.HasPrefix(said, "updated qbs to 1.3.0\ncould not update the skills: ") || !strings.Contains(said, filepath.FromSlash(inTheWay)) || !strings.HasSuffix(said, "\nupdated the agents\nupdated the shared instructions\nqbs: not everything is updated; run qbs update again to finish\n") {
		t.Errorf("it says %q, %v", said, err)
	}
	qbs.is(newest)
	s.marked(true, others...)
	s.marked(false, wizards[1], wizards[3])

	s.remove(inTheWay)
	release.Files = nil // a download fails from here on
	if said, err := qbs.run("update"); err != nil || !strings.HasPrefix(said, "qbs 1.3.0 is the latest version already\nupdated the skills\n") {
		t.Errorf("a second time it says %q, %v", said, err)
	}
	s.marked(true, wizards...)
}

// The skills fail alone in the test above; here each other part does.
func TestUpdateFinishesTheNextTimeWhenAnotherPartFailedAlone(t *testing.T) {
	for part, c := range map[string]struct {
		inTheWay string
		put      func(path string) error
	}{
		// A file of the user's own under the name of an agent, which qbs leaves alone.
		"agents": {".claude/agents/explorer.md", func(path string) error { return os.WriteFile(path, []byte("mine"), 0o644) }},
		// A folder where a file goes.
		"shared instructions": {".codex/AGENTS.md", func(path string) error { return os.Mkdir(path, 0o755) }},
	} {
		t.Run(part, func(t *testing.T) {
			computer := newComputer(t)
			s := newSynced(t, computer.Path("."))
			s.sync("")
			publishNewest(t)
			qbs := install(t, version)
			s.remove(c.inTheWay)
			if err := c.put(filepath.Join(s.home, c.inTheWay)); err != nil {
				t.Fatal(err)
			}
			said, err := qbs.run("update")
			if err == nil || !strings.Contains(said, "could not update the "+part+": ") || strings.Count(said, "could not update") != 1 || !strings.Contains(said, "updated the skills\n") {
				t.Errorf("it says %q, %v", said, err)
			}
			s.marked(true, wizards...)

			s.remove(c.inTheWay)
			if said, err := qbs.run("update"); err != nil || !strings.Contains(said, "updated the "+part+"\n") {
				t.Errorf("a second time it says %q, %v", said, err)
			}
			s.marked(true, others...)
		})
	}
}

func TestUpdateThatCannotReplaceQbsLeavesEverythingAsItWas(t *testing.T) {
	c := newComputer(t)
	s := newSynced(t, c.Path("."))
	s.sync("")
	s.earlier("wizard")
	qbs := install(t, version)
	program, err := os.ReadFile(qbs.path)
	if err != nil {
		t.Fatal(err)
	}
	before := s.files()
	for why, spoil := range map[string]func() *machine.Release{
		"checksum mismatch": func() *machine.Release {
			release := publishNewest(t)
			release.Files["SHA256SUMS"] = strings.NewReplacer("0", "1", "1", "0").Replace(release.Files["SHA256SUMS"][:64]) + release.Files["SHA256SUMS"][64:]
			return release
		},
		"does not start": func() *machine.Release { return publish(t, newest, []byte("not a program")) },
	} {
		spoil()
		if said, err := qbs.run("update"); err == nil || !strings.Contains(said, why) {
			t.Errorf("%s: it says %q, %v", why, said, err)
		}
		if now, err := os.ReadFile(qbs.path); err != nil || !bytes.Equal(now, program) {
			t.Errorf("%s: qbs changed, %v", why, err)
		}
		if beside, err := os.ReadDir(filepath.Dir(qbs.path)); err != nil || len(beside) != 1 {
			t.Errorf("%s: %d files beside qbs, %v", why, len(beside), err)
		}
		if !maps.Equal(before, s.files()) {
			t.Errorf("%s: another part changed", why)
		}
	}
}

func TestUpdateInstallsNoPartThatWasNeverThere(t *testing.T) {
	c := newComputer(t)
	qbs := install(t, version)
	own := qbs.window(t)
	if err := os.Remove(filepath.Dir(own.exe)); runtime.GOOS != "windows" && err != nil {
		t.Fatal(err)
	}
	s := newSynced(t, c.Path("."))
	publishNewest(t)
	if said, err := qbs.run("update"); err != nil || said != "updated qbs to 1.3.0\n" {
		t.Errorf("it says %q, %v", said, err)
	}
	for _, dir := range []string{".qbs", ".agents", ".claude/skills", ".claude/rules", ".codex", ".config/opencode"} {
		if _, err := os.Stat(filepath.Join(s.home, dir)); !os.IsNotExist(err) {
			t.Errorf("%s is there: %v", dir, err)
		}
	}
	for _, path := range []string{own.exe, own.version} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("something of the window is in Windows: %v", err)
		}
	}
	if own.windows != nil {
		if _, err := os.Stat(filepath.Dir(own.exe)); !os.IsNotExist(err) {
			t.Errorf("a folder for the window is in Windows: %v", err)
		}
	}
}

// The earlier version answers as each did that does not know qbs finish-update.
func TestUpdateToAnEarlierVersionNamesTheRest(t *testing.T) {
	c := newComputer(t)
	qbs := install(t, version)
	qbs.window(t).put("an earlier window")
	s := newSynced(t, c.Path("."))
	s.sync("")
	s.earlier("wizard")
	publish(t, "1.0.0", machine.Carrying(t, "#!/bin/sh\n[ \"$*\" = --version ] && echo qbs 1.0.0 && exit\necho \"qbs: unknown command \\\"$1\\\"\" >&2\nexit 1\n"))
	before := s.files()

	said, err := qbs.run("update", "1.0.0")
	if err != nil {
		t.Fatalf("%v: %s", err, said)
	}
	lines := strings.Split(strings.TrimSpace(said), "\n")
	if last := lines[len(lines)-1]; len(lines) != 2 || lines[0] != "updated qbs to 1.0.0" || !strings.Contains(last, "qbs sync") || !strings.Contains(last, "qbs app --icon <folder>") {
		t.Errorf("it says %q", said)
	}
	qbs.is("1.0.0")
	if !maps.Equal(before, s.files()) {
		t.Error("it changed more than qbs")
	}
}

func TestUpdateWithSudoReplacesOnlyQbs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no sudo, unshare or root to run qbs as")
	}
	// Root in a namespace of its own, which some systems do not let a user make.
	if said, err := exec.Command("unshare", "--map-root-user", "true").CombinedOutput(); err != nil {
		t.Skipf("no root to run as: %v: %s", err, said)
	}
	c := newComputer(t)
	standInWSL(t, "nat")
	own := standInWindows(t).ownWindow(t)
	own.put("an earlier window")
	s := newSynced(t, c.Path("."))
	s.sync("")
	publishNewest(t)
	qbs, before := install(t, version), s.files()
	withSudo := func(args ...string) (string, error) {
		cmd := exec.Command("unshare", append([]string{"--map-root-user", qbs.path, "update"}, args...)...)
		cmd.Env = append(environment(), "SUDO_UID=1000")
		said, err := cmd.CombinedOutput()
		return string(said), err
	}
	said, err := withSudo()
	if want := "updated qbs to 1.3.0\nTo update the skills, agents, shared instructions and Windows window, run qbs update again without sudo.\n"; err != nil || said != want {
		t.Errorf("it says %q, %v, want %q", said, err, want)
	}
	qbs.is(newest)
	said, err = withSudo(newest)
	if err != nil || !strings.Contains(said, "qbs sync for") || !strings.Contains(said, "qbs app --icon <folder>") {
		t.Errorf("with a version it says %q, %v", said, err)
	}
	own.holds("an earlier window")
	if !maps.Equal(before, s.files()) {
		t.Error("it changed more than qbs")
	}
}
