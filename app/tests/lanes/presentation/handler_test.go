package presentation_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	lanespage "github.com/apourman/qbs/app/lanes/presentation"
)

// taken is a qbs beside which another looks after the folder.
type taken struct{}

func (taken) Execute(string) bool { return false }

// The pages of such a one change nothing, and say why.
func TestAQbsBesideAnotherChangesNoWorker(t *testing.T) {
	handler := lanespage.Lanes{LookAfter: taken{}}.Handler()
	for _, path := range []string{"/api/lanes/harbor/give", "/api/lanes/harbor/stop", "/api/lanes/harbor/chat", "/api/lanes/stop"} {
		said := httptest.NewRecorder()
		handler.ServeHTTP(said, httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}")))
		if said.Code != http.StatusConflict || !strings.Contains(said.Body.String(), "Another qbs") {
			t.Errorf("%s: %d %s", path, said.Code, said.Body)
		}
	}
	said := httptest.NewRecorder()
	handler.ServeHTTP(said, httptest.NewRequest(http.MethodGet, "/api/elsewhere", nil))
	if !strings.Contains(said.Body.String(), "Another qbs") {
		t.Errorf("the page is told %s", said.Body)
	}
}
