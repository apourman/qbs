package data_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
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

// offline is a transport that gets nowhere.
type offline struct{}

func (offline) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no such host")
}

func TestGitHubReadsReleases(t *testing.T) {
	github := data.GitHub{Client: &http.Client{Transport: pages{
		"https://api.github.com/repos/apourman/qbs/releases/latest":           `{"tag_name": "v1.2.3", "body": "## What's new"}`,
		"https://github.com/apourman/qbs/releases/download/v1.2.3/SHA256SUMS": "sums",
	}}}
	if tag, notes, err := github.Latest(); err != nil || tag != "v1.2.3" || notes != "## What's new" {
		t.Errorf("Latest = %q, %q, %v", tag, notes, err)
	}
	if file, err := github.Download("1.2.3", "SHA256SUMS"); err != nil || string(file) != "sums" {
		t.Errorf("Download = %q, %v", file, err)
	}
	if file, err := github.Download("9.9.9", "SHA256SUMS"); err == nil {
		t.Errorf("Download of a missing release = %q, want an error", file)
	}
	var turnedAway shared.TurnedAway
	if tag, _, err := (data.GitHub{Client: &http.Client{Transport: pages{}}}).Latest(); !errors.As(err, &turnedAway) {
		t.Errorf("Latest without a release = %q, %v, want to be turned away", tag, err)
	}
	var unreachable shared.Unreachable
	if tag, _, err := (data.GitHub{Client: &http.Client{Transport: offline{}}}).Latest(); !errors.As(err, &unreachable) {
		t.Errorf("Latest offline = %q, %v, want that GitHub is unreachable", tag, err)
	}
}
