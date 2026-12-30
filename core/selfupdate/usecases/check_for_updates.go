package usecases

import (
	"errors"
	"strings"
	"time"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// CheckForUpdatesUseCase asks GitHub for the latest release. Nothing runs it but a click.
type CheckForUpdatesUseCase struct {
	releases selfupdate.Releases
	checks   selfupdate.Checks
}

// NewCheckForUpdatesUseCase returns the use case over releases, which keeps the answer in
// checks.
func NewCheckForUpdatesUseCase(releases selfupdate.Releases, checks selfupdate.Checks) CheckForUpdatesUseCase {
	return CheckForUpdatesUseCase{releases, checks}
}

// Execute keeps what GitHub answers. When there is no answer, the last one stays, and
// refusal says why.
func (u CheckForUpdatesUseCase) Execute() (refusal string, err error) {
	tag, notes, err := u.releases.Latest()
	version := strings.TrimPrefix(tag, "v")
	var unreachable shared.Unreachable
	var turnedAway shared.TurnedAway
	switch {
	case errors.As(err, &unreachable):
		return "qbs could not reach GitHub. Check your internet connection and try again.", nil
	case errors.As(err, &turnedAway):
		return "GitHub turned qbs away. Try again later.", nil
	case err != nil || !shared.Released(version):
		return "qbs could not read what GitHub answered. Try again later.", nil
	}
	return "", u.checks.Keep(selfupdate.Check{At: time.Now(), Latest: version, News: selfupdate.News(notes)})
}
