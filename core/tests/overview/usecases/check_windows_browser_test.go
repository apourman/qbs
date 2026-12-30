package usecases_test

import (
	"errors"
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
)

type networking struct {
	mode overview.NetworkingMode
	err  error
}

func (n networking) Mode() (overview.NetworkingMode, error) { return n.mode, n.err }

func TestCheckWindowsBrowser(t *testing.T) {
	for _, c := range []struct {
		networking networking
		refused    bool
	}{
		{networking{mode: "consomme"}, true},
		{networking{mode: "virtioproxy"}, true},
		{networking{mode: "mirrored"}, false},
		{networking{mode: "consomme", err: errors.New("no wslinfo")}, false},
	} {
		if _, refused := app.NewCheckWindowsBrowserUseCase(c.networking).Execute(); refused != c.refused {
			t.Errorf("%q, %v: refused %v, want %v", c.networking.mode, c.networking.err, refused, c.refused)
		}
	}
}
