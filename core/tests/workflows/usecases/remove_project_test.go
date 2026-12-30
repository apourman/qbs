package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

type hides struct {
	did *[]string
	err error
}

func (h hides) Execute(name string) error { *h.did = append(*h.did, "hid "+name); return h.err }

type clears struct{ did *[]string }

func (c clears) Execute(_ context.Context, project lanes.Project) error {
	*c.did = append(*c.did, "cleared "+project.Name)
	return nil
}

func TestRemovingAProjectClearsItsLaneOnceItIsOffTheList(t *testing.T) {
	find := func(name string) (lanes.Project, error) { return lanes.Project{Name: name}, nil }
	for _, c := range []struct {
		err  error
		want []string
	}{{nil, []string{"hid harbor", "cleared harbor"}}, {errors.New("no"), []string{"hid harbor"}}} {
		var did []string
		err := workflows.NewRemoveProjectUseCase(hides{&did, c.err}, clears{&did}, find).Execute("harbor")
		if !errors.Is(err, c.err) || !slices.Equal(did, c.want) {
			t.Errorf("it %v, %v", did, err)
		}
	}
}
