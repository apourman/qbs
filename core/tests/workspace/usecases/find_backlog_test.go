package usecases_test

import (
	"path/filepath"
	"testing"

	app "github.com/apourman/qbs/core/workspace/usecases"
)

func TestFindBacklogSharesThePrimaryCheckoutsBacklog(t *testing.T) {
	files := newDisk(nil)
	findBacklog := app.NewFindBacklogUseCase(git{repo: linked}, files)

	if _, _, err := findBacklog.Execute("/linked"); err == nil || filepath.ToSlash(err.Error()) != "no backlog in /repo; run qbs init first" {
		t.Errorf("without a backlog: %v", err)
	}

	_ = files.MkdirAll("/repo/.backlog")
	root, items, err := findBacklog.Execute("/linked")
	if err != nil || filepath.ToSlash(root) != "/repo" || filepath.ToSlash(items) != "/repo/.backlog/items" {
		t.Fatalf("got %q, %q, %v", root, items, err)
	}
	if info, err := files.Stat(items); err != nil || !info.IsDir() {
		t.Errorf("%s: %v", items, err)
	}
}
