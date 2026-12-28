package data_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/apourman/qbs/qbs/selfupdate/data"
)

// pages is a transport that serves each URL's page, and 404 for the rest.
type pages map[string]string

func (p pages) RoundTrip(r *http.Request) (*http.Response, error) {
	page, ok := p[r.URL.String()]
	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(page)), Request: r}, nil
}

func TestGitHubReadsReleases(t *testing.T) {
	github := data.GitHub{Client: &http.Client{Transport: pages{
		"https://api.github.com/repos/apourman/qbs/releases/latest":           `{"tag_name": "v1.2.3"}`,
		"https://github.com/apourman/qbs/releases/download/v1.2.3/SHA256SUMS": "sums",
	}}}
	if tag, err := github.Latest(); err != nil || tag != "v1.2.3" {
		t.Errorf("Latest = %q, %v", tag, err)
	}
	if file, err := github.Download("1.2.3", "SHA256SUMS"); err != nil || string(file) != "sums" {
		t.Errorf("Download = %q, %v", file, err)
	}
	if file, err := github.Download("9.9.9", "SHA256SUMS"); err == nil {
		t.Errorf("Download of a missing release = %q, want an error", file)
	}
	if tag, err := (data.GitHub{Client: &http.Client{Transport: pages{}}}).Latest(); err == nil {
		t.Errorf("Latest without a release = %q, want an error", tag)
	}
}
