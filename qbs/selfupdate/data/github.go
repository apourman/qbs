// Package data reaches the qbs releases on GitHub and the installed
// executable.
package data

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

const repository = "apourman/qbs"

// GitHub implements domain.Releases with qbs's GitHub releases.
type GitHub struct{ Client *http.Client }

// Latest asks GitHub for the tag of the latest release.
func (g GitHub) Latest() (string, error) {
	resp, err := g.Client.Get("https://api.github.com/repos/" + repository + "/releases/latest")
	if err != nil {
		return "", fmt.Errorf("check for the latest release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("check for the latest release: GitHub returned %s", resp.Status)
	}
	var release struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", fmt.Errorf("read latest release: %w", err)
	}
	return release.TagName, nil
}

// Download reads one file of a release into memory; an archive is a few
// megabytes.
func (g GitHub) Download(version, name string) ([]byte, error) {
	resp, err := g.Client.Get(fmt.Sprintf("https://github.com/%s/releases/download/v%s/%s", repository, version, name))
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: GitHub returned %s", name, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	return data, nil
}
