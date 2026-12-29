package usecases_test

import (
	"testing"
	"time"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	"github.com/apourman/qbs/core/backlog/usecases"
)

func TestCreateItemFillsDefaultsAndNeedsATitle(t *testing.T) {
	s := two()
	createItem := usecases.NewCreateItemUseCase(s)
	made, err := createItem.Execute(backlog.Item{"title": "C"})
	if err != nil || made.Refusal != "" || made.Item["id"] != "003-c" || made.Item["status"] != "open" || made.Item["created"] != time.Now().Format("2006-01-02") {
		t.Errorf("Execute() = %+v, %v, want an open item created today", made, err)
	}
	made, err = createItem.Execute(backlog.Item{"title": " "})
	if err != nil || made.Refusal != backlog.NoTitle || s.saved != 1 {
		t.Errorf("without a title: %+v, %v, %d saved, want a refusal and nothing more saved", made, err, s.saved)
	}
}
