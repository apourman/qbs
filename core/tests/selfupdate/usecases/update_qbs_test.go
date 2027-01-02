package usecases_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	app "github.com/apourman/qbs/core/selfupdate/usecases"
)

// published is a Releases over the files of each release by "version/name".
type published struct {
	latest, notes string
	err           error // why GitHub does not name the latest
	files         map[string]string
}

func (p published) Latest() (string, string, error) {
	if p.err == nil && p.latest == "" {
		p.err = errors.New("offline")
	}
	return p.latest, p.notes, p.err
}

func (p published) Download(version, name string) ([]byte, error) {
	file, ok := p.files[version+"/"+name]
	if !ok {
		return nil, fmt.Errorf("no %s in %s", name, version)
	}
	return []byte(file), nil
}

// installed is an Executable that holds the archive it was last replaced with.
type installed struct {
	os, archive string
	bySudo      bool
	locked      bool // whether the user may not replace it
	status      int  // what it ends with when it is to finish an update
	finished    int  // how often it was asked to
	version     string
	cleared     bool // whether what earlier updates left was to be deleted
	taken       bool // whether Windows took it for a virus, so that the earlier one can come back
}

func (i *installed) PutBack() bool { return i.taken }

func (i *installed) ClearReplaced() { i.cleared = true }

func (i *installed) BySudo() bool { return i.bySudo }

func (i *installed) Installed() (string, error) { return i.version, nil }

func (i *installed) Replaceable() bool { return !i.locked }

func (i *installed) Finish(report func(string)) (string, int) {
	i.finished++
	report("updating the skills")
	return "updated the skills\n", i.status
}

func (i *installed) Platform() selfupdate.Platform {
	return selfupdate.Platform{OS: i.os, Arch: "amd64"}
}

func (i *installed) Replace(archive []byte) error { i.archive = string(archive); return nil }

func TestUpdateQbsReplacesTheExecutableOnlyWithACheckedRelease(t *testing.T) {
	sums := func(content, version string) string {
		return fmt.Sprintf("%x  qbs_%s_linux_amd64.tar.gz\n", sha256.Sum256([]byte(content)), version)
	}
	const running = "1.1.0"
	files := map[string]string{
		"1.1.0/qbs_1.1.0_linux_amd64.tar.gz": "same",
		"1.1.0/SHA256SUMS":                   sums("same", "1.1.0"),
		"1.2.3/qbs_1.2.3_linux_amd64.tar.gz": "new",
		"1.2.3/SHA256SUMS":                   sums("new", "1.2.3") + fmt.Sprintf("%x  qbs_1.2.3_windows_amd64.zip\n", sha256.Sum256([]byte("new for Windows"))),
		"1.0.0/qbs_1.0.0_linux_amd64.tar.gz": "old",
		"1.0.0/SHA256SUMS":                   sums("old", "1.0.0"),
		"6.6.6/qbs_6.6.6_linux_amd64.tar.gz": "tampered",
		"6.6.6/SHA256SUMS":                   sums("genuine", "6.6.6"),
		"7.7.7/qbs_7.7.7_linux_amd64.tar.gz": "no checksums",
		"1.2.3/qbs_1.2.3_windows_amd64.zip":  "new for Windows",
	}
	for _, c := range []struct {
		name, os, latest, asked string
		version, archive        string // empty when it must refuse
	}{
		{"latest", "linux", "v1.2.3", "", "1.2.3", "new"},
		{"latest already", "linux", "v" + running, "", running, ""},
		{"latest already, but asked for", "linux", "v" + running, running, running, "same"},
		{"asked for", "linux", "v1.2.3", "1.0.0", "1.0.0", "old"},
		{"asked for with a v", "linux", "", "v1.0.0", "1.0.0", "old"},
		{"wrong checksum", "linux", "", "6.6.6", "", ""},
		{"no checksums", "linux", "", "7.7.7", "", ""},
		{"no such release", "linux", "", "9.9.9", "", ""},
		{"not a version", "linux", "", "x/1.2.3", "", ""},
		{"latest unknown", "linux", "", "", "", ""},
		{"latest has no tag", "linux", "v", "", "", ""},
		{"Windows", "windows", "v1.2.3", "", "1.2.3", "new for Windows"},
	} {
		executable := &installed{os: c.os}
		updateQbs := app.NewUpdateQbsUseCase(published{latest: c.latest, files: files}, executable, running)
		qbs, err := updateQbs.Execute(c.asked)
		if want := (app.UpdatedQbs{Version: c.version, Replaced: c.archive != ""}); qbs != want || (err == nil) != (c.version != "") || executable.archive != c.archive {
			t.Errorf("%s: Execute = %+v, %v leaving %q; want %+v leaving %q", c.name, qbs, err, executable.archive, want, c.archive)
		}
	}
}

// A beta is newer than the latest release, which GitHub names without it. Only the release after
// it takes its place, unless the user asks for another.
func TestUpdateQbsKeepsABetaUntilItsRelease(t *testing.T) {
	files := map[string]string{}
	for _, version := range []string{"1.1.0", "1.2.0"} {
		name := "qbs_" + version + "_linux_amd64.tar.gz"
		files[version+"/"+name] = version
		files[version+"/SHA256SUMS"] = fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(version)), name)
	}
	for _, c := range []struct{ latest, asked, archive string }{
		{"v1.1.0", "", ""},
		{"v1.1.0", "1.1.0", "1.1.0"},
		{"v1.2.0", "", "1.2.0"},
	} {
		executable := &installed{os: "linux"}
		qbs, err := app.NewUpdateQbsUseCase(published{latest: c.latest, files: files}, executable, "1.2.0-beta.3").Execute(c.asked)
		want := app.UpdatedQbs{Version: "1.2.0-beta.3"}
		if c.archive != "" {
			want = app.UpdatedQbs{Version: c.archive, Replaced: true}
		}
		if qbs != want || err != nil || executable.archive != c.archive {
			t.Errorf("latest %s, asked for %q: %+v, %v leaving %q", c.latest, c.asked, qbs, err, executable.archive)
		}
	}
}
