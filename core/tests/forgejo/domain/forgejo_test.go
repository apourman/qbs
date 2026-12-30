package domain_test

import (
	"strings"
	"testing"

	"github.com/apourman/qbs/core/forgejo/domain"
)

func TestPasswordRefusal(t *testing.T) {
	for password, ok := range map[string]bool{
		"":                       false,
		"seven77":                false,
		"eight888":               true,
		"ünïcödé!":               true,
		"with a space":           true,
		"two\nlines":             false,
		strings.Repeat("x", 201): false,
	} {
		if refusal := domain.PasswordRefusal(password); (refusal == "") != ok {
			t.Errorf("%q: %q", password, refusal)
		}
	}
}
