package domain_test

import (
	"crypto/sha256"
	"fmt"
	"testing"

	selfupdate "github.com/apourman/qbs/qbs/selfupdate/domain"
)

func TestCheckVersion(t *testing.T) {
	for version, ok := range map[string]bool{"1.2.3": true, "": false, "../1.2.3": false, `1\2`: false} {
		if err := selfupdate.CheckVersion(version); (err == nil) != ok {
			t.Errorf("CheckVersion(%q) = %v, want ok=%t", version, err, ok)
		}
	}
}

func TestCheckChecksum(t *testing.T) {
	const name = "qbs_1.2.3_linux_amd64.tar.gz"
	file := []byte("archive")
	sum := fmt.Sprintf("%X", sha256.Sum256(file)) // upper case matches too
	other := fmt.Sprintf("%x", sha256.Sum256([]byte("other")))
	for _, c := range []struct {
		name, checksums string
		ok              bool
	}{
		{"listed", other + "  qbs_1.2.3_darwin_arm64.tar.gz\n" + sum + "  " + name + "\n", true},
		{"listed with a directory", sum + "  dist/" + name + "\n", true},
		{"another sum", other + "  " + name + "\n", false},
		{"right sum for another file", sum + "  qbs_1.2.3_darwin_arm64.tar.gz\n", false},
		{"no sum", name + "\n", false},
		{"empty", "", false},
	} {
		if err := selfupdate.CheckChecksum(file, []byte(c.checksums), name); (err == nil) != c.ok {
			t.Errorf("%s: CheckChecksum = %v, want ok=%t", c.name, err, c.ok)
		}
	}
}
