package domain

import (
	"strings"
	"time"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Check is what GitHub answered when the user last asked for the latest release.
type Check struct {
	At time.Time
	// Latest is the version of that release, or "" when the user never asked.
	Latest string
	// News says in up to three sentences what that release brings, as plain text.
	News []string
}

// Offline tells the user that GitHub gave no answer.
const Offline = "qbs could not reach GitHub. Check your internet connection and try again."

// TakenForVirus tells the user why Windows left them with the qbs that they had.
const TakenForVirus = "Windows took the new qbs for a virus. The earlier version is still there and works. Try again later."

// Newer reports whether the release is newer than the qbs of version, which runs. A qbs
// that is not from a release compares nothing.
func (c Check) Newer(version string) bool {
	return shared.Released(version) && shared.Released(c.Latest) && shared.Older(version, c.Latest)
}

// Offers reports whether a user who was shown version may install it: newer says whether
// Latest still is something to install.
func (c Check) Offers(version string, newer bool) bool { return newer && c.Latest == version }

// Page is where people read about the release.
func (c Check) Page() string {
	return "https://github.com/" + shared.Repository + "/releases/tag/v" + c.Latest
}

// Of what a release says is new, the page shows so many sentences of so many characters.
const (
	maxNews     = 3
	maxSentence = 200
)

// News returns the sentences that notes, the text of a release, begins with, as
// contracts/release-notes.md describes, or none. It never takes any from the rest.
func News(notes string) (news []string) {
	heading, rest, _ := strings.Cut(notes, "\n")
	if strings.TrimRight(heading, " \r") != "## What's new" {
		return nil
	}
	for line := range strings.Lines(rest) {
		if strings.HasPrefix(line, "## ") || len(news) == maxNews {
			break
		}
		sentence, ok := strings.CutPrefix(line, "- ")
		if sentence = strings.TrimSpace(sentence); !ok || sentence == "" {
			continue
		}
		if letters := []rune(sentence); len(letters) > maxSentence {
			sentence = strings.TrimSpace(string(letters[:maxSentence-1])) + "…"
		}
		news = append(news, sentence)
	}
	return news
}
