package usecases_test

import (
	"testing"

	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestAForgejoThatRefusesFromTheStartIsShown(t *testing.T) {
	d := newDesk()
	d.forgejo.fails = map[string]error{"make": shared.NotSent{Why: shared.NotPrivate, Says: "Everybody can see it."}}
	_ = d.save()
	if at := d.show(t).Places[0]; !at.On || !at.Attention || at.Problem != "Everybody can see it." {
		t.Errorf("it shows %+v", at)
	}
}
