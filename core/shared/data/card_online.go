package data

import (
	"regexp"
	"strings"
)

var (
	onlineField = regexp.MustCompile(`(?mi)^save-online[ \t]*:[ \t]*(.*?)[ \t\r]*$`)
	notAsked    = regexp.MustCompile(`(?mi)^save-online-asked[ \t]*:[ \t]*"?(?:false|no|off)"?[ \t\r]*(?:#.*)?$\n?`)
	yes         = regexp.MustCompile(`(?i)^(?:true|yes|on)$`)
)

// SavedOnline returns what the text of a card says about saving its project's notes online:
// asked is false while nobody has chosen. Whatever is not a clear yes is a no.
func SavedOnline(card string) (online, asked bool) {
	lines := onlineField.FindAllStringSubmatch(card, -1)
	for _, line := range lines {
		if !yes.MatchString(value(line[1])) {
			return false, !notAsked.MatchString(card)
		}
	}
	return len(lines) > 0, len(lines) > 0
}

// MarkedUnasked reports whether the card has the line that says that nobody has chosen.
func MarkedUnasked(card string) bool { return notAsked.MatchString(card) }

// WithOnline returns the text of a card that says so. One without front matter stays as it is.
func WithOnline(card string, online bool) string {
	line := "save-online: false"
	if online {
		line = "save-online: true"
	}
	card = notAsked.ReplaceAllString(card, "")
	if onlineField.MatchString(card) {
		return onlineField.ReplaceAllString(card, line)
	}
	if front, rest, ok := strings.Cut(card, "\n---"); ok && strings.HasPrefix(card, "---") {
		return front + "\n" + line + "\n---" + rest
	}
	return card
}
