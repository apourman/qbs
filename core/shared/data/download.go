package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Download writes what is at url, on GitHub, to the file to, and refuses it unless it has checksum, that of
// the file that qbs was tested with. report, which may be nil, gets each percent of it once.
func Download(ctx context.Context, client *http.Client, url, checksum, to string, report func(percent int)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("GitHub did not answer, so check the connection and try again")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return shared.TurnedAway(resp.Status)
	}
	file, err := os.Create(to)
	if err != nil {
		return err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, sum, &meter{of: resp.ContentLength, report: report}), resp.Body); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != checksum {
		return shared.ChecksumError("it is not the file that qbs was tested with, so nothing was installed")
	}
	return file.Close()
}

// meter reports each percent of a download once.
type meter struct {
	of, got int64
	percent int
	report  func(percent int)
}

func (m *meter) Write(data []byte) (int, error) {
	m.got += int64(len(data))
	if m.of > 0 && m.report != nil {
		if percent := int(m.got * 100 / m.of); percent != m.percent {
			m.percent = percent
			m.report(percent)
		}
	}
	return len(data), nil
}
