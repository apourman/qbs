package usecases_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"

	selfupdate "github.com/apourman/qbs/qbs/selfupdate/domain"
	app "github.com/apourman/qbs/qbs/selfupdate/usecases"
)

// published is a Releases over the files of each release by "version/name".
type published struct {
	latest string
	files  map[string]string
}

func (p published) Latest() (string, error) {
	if p.latest == "" {
		return "", errors.New("offline")
	}
	return p.latest, nil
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
}

func (i *installed) Platform() selfupdate.Platform {
	return selfupdate.Platform{OS: i.os, Arch: "amd64"}
}

func (i *installed) Replace(archive []byte) error { i.archive = string(archive); return nil }

func TestUpdateQbsReplacesTheExecutableOnlyWithACheckedRelease(t *testing.T) {
	const archive = "qbs_%s_linux_amd64.tar.gz"
	sums := func(content, version string) string {
		return fmt.Sprintf("%x  "+archive+"\n", sha256.Sum256([]byte(content)), version)
	}
	files := map[string]string{
		"1.2.3/" + fmt.Sprintf(archive, "1.2.3"): "new",
		"1.2.3/SHA256SUMS":                       sums("new", "1.2.3"),
		"1.0.0/" + fmt.Sprintf(archive, "1.0.0"): "old",
		"1.0.0/SHA256SUMS":                       sums("old", "1.0.0"),
		"6.6.6/" + fmt.Sprintf(archive, "6.6.6"): "tampered",
		"6.6.6/SHA256SUMS":                       sums("genuine", "6.6.6"),
		"7.7.7/" + fmt.Sprintf(archive, "7.7.7"): "no checksums",
	}
	for _, c := range []struct {
		name, os, latest, asked string
		version, archive        string // empty when it must refuse
	}{
		{"latest", "linux", "v1.2.3", "", "1.2.3", "new"},
		{"asked for", "linux", "v1.2.3", "1.0.0", "1.0.0", "old"},
		{"asked for with a v", "linux", "", "v1.0.0", "1.0.0", "old"},
		{"wrong checksum", "linux", "", "6.6.6", "", ""},
		{"no checksums", "linux", "", "7.7.7", "", ""},
		{"no such release", "linux", "", "9.9.9", "", ""},
		{"not a version", "linux", "", "x/1.2.3", "", ""},
		{"latest unknown", "linux", "", "", "", ""},
		{"latest has no tag", "linux", "v", "", "", ""},
		{"Windows", "windows", "v1.2.3", "", "", ""},
	} {
		executable := &installed{os: c.os}
		updateQbs := app.NewUpdateQbsUseCase(published{c.latest, files}, executable)
		version, err := updateQbs.Execute(c.asked)
		if version != c.version || (err == nil) != (c.version != "") || executable.archive != c.archive {
			t.Errorf("%s: Execute = %q, %v leaving %q; want %q leaving %q", c.name, version, err, executable.archive, c.version, c.archive)
		}
	}
}
