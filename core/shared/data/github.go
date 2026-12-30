package data

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// maxRelease is more than GitHub takes for the text of a release, and what comes with it.
const maxRelease = 4 << 20

// GitHub implements domain.Releases with qbs's GitHub releases.
type GitHub struct{ Client *http.Client }

// Latest asks GitHub for the tag and the text of the latest release, in one request that
// says nothing about the user.
func (g GitHub) Latest() (tag, notes string, err error) {
	resp, err := g.Client.Get("https://api.github.com/repos/" + shared.Repository + "/releases/latest")
	if err != nil {
		return "", "", fmt.Errorf("check for the latest release: %w", shared.Unreachable{Err: err})
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("check for the latest release: %w", shared.TurnedAway(resp.Status))
	}
	var release struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxRelease)).Decode(&release); err != nil {
		return "", "", fmt.Errorf("read latest release: %w", err)
	}
	return release.TagName, release.Body, nil
}

// Download reads one file of a release into memory; each is a few megabytes.
func (g GitHub) Download(version, name string) ([]byte, error) {
	resp, err := g.Client.Get(fmt.Sprintf("https://github.com/%s/releases/download/v%s/%s", shared.Repository, version, name))
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, shared.Unreachable{Err: err})
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: GitHub returned %s", name, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, shared.Unreachable{Err: err})
	}
	return data, nil
}
