package domain_test

import (
	"testing"

	"github.com/apourman/qbs/core/projects/domain"
)

func TestTheNoteSaysWhichLargeFilesAreNotSavedAndWhatToDo(t *testing.T) {
	for want, left := range map[string]domain.LargeLeft{
		"":                                {All: 3},
		"1 large file is not in Forgejo.": {Here: 1},
		"2 large files are not in Forgejo. Forgejo answered 413: too large.":                                                                                                                             {Here: 2, Why: "Forgejo answered 413: too large"},
		"1 large file is not in Forgejo. It is not in the project's folder either, so qbs cannot send it. Run git lfs push --all origin on a computer that has it.":                                      {Away: 1},
		"5 large files are not in Forgejo. 2 of them are not in the project's folder either, so qbs cannot send them. Run git lfs push --all origin on a computer that has them.":                        {Here: 3, Away: 2},
		"2 large files are not in Forgejo. They are not in the project's folder either, so qbs cannot send them. Run git lfs fetch --all https://github.com/me/box.git in that folder, then save again.": {Away: 2, From: "https://github.com/me/box.git"},
	} {
		if got := left.Note(); got != want {
			t.Errorf("%+v: %q", left, got)
		}
	}
	if got := (domain.Sending{Files: 2, Sent: 5 << 30, Size: 20 << 30}).String(); got != "Sending 2 large files, 25%" {
		t.Error(got)
	}
}
