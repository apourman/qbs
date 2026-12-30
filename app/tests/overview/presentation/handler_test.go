package presentation_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/apourman/qbs/app/overview/presentation"
)

// qbs app guards the page a second time, so only a test of the handler alone sees
// whether the handler does.
func TestHandlerRefusesWhatAnotherWebsiteCouldSend(t *testing.T) {
	h := presentation.Handler(presentation.Page{})
	for name, c := range map[string]struct {
		method, url, contentType string
		want                     int
	}{
		"another host": {"GET", "http://evil.example/", "", http.StatusForbidden},
		"a plain form": {"POST", "http://localhost/api/projects", "text/plain", http.StatusUnsupportedMediaType},
		"this page":    {"GET", "http://localhost/", "", http.StatusOK},
	} {
		req := httptest.NewRequest(c.method, c.url, strings.NewReader("{}"))
		req.Header.Set("Content-Type", c.contentType)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s = %d, want %d", name, rec.Code, c.want)
		}
		if frame := rec.Header().Get("X-Frame-Options"); c.want == http.StatusOK && frame != "SAMEORIGIN" {
			t.Errorf("another website may show the page inside its own: X-Frame-Options %q", frame)
		}
	}
}
