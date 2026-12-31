package usecases_test

import (
	"context"
	"errors"
	"testing"

	making "github.com/apourman/qbs/core/projects/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

type failingGit struct{ err error }

func (failingGit) State() shared.GitState        { return shared.GitState{Missing: true} }
func (g failingGit) Bring(context.Context) error { return g.err }

func TestGettingGitSaysWhyThereIsStillNone(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{{nil, ""}, {errors.New("qbs could not get Git: offline"), "qbs could not get Git: offline"}} {
		if got := making.NewGetGitUseCase(failingGit{c.err}).Execute(context.Background()); got != c.want {
			t.Errorf("with %v it says %q", c.err, got)
		}
	}
}
