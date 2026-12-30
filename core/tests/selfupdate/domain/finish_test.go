package domain_test

import (
	"testing"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
)

func TestBySudoIsRootForAnotherUser(t *testing.T) {
	for _, c := range []struct {
		uid  int
		sudo string
		want bool
	}{
		{1000, "", false},
		{0, "", false}, // root itself, as in a container
		{0, "0", false},
		{0, "1000", true},
		{1000, "0", false}, // root became this user, whose home it is
	} {
		if got := selfupdate.BySudo(c.uid, c.sudo); got != c.want {
			t.Errorf("BySudo(%d, %q) = %v", c.uid, c.sudo, got)
		}
	}
}
