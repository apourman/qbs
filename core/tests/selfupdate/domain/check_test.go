package domain_test

import (
	"slices"
	"strings"
	"testing"

	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
)

func TestNewsIsOnlyWhatTheReleaseSaysIsNew(t *testing.T) {
	const heading = "## What's new\n\n"
	for name, c := range map[string]struct {
		notes string
		want  []string
	}{
		"as the contract has it":  {heading + "- One.\n- Two.\n\n## New\n\n- **The patch notes.**\n", []string{"One.", "Two."}},
		"edited on GitHub's page": {"## What's new\r\n\r\n- One.\r\n- Two.\r\n\r\n## New\r\n- Not this.\r\n", []string{"One.", "Two."}},
		"nothing after it":        {heading + "- One.", []string{"One."}},
		"too many":                {heading + "- One.\n- Two.\n- Three.\n- Four.\n", []string{"One.", "Two.", "Three."}},
		"HTML stays text":         {heading + "- <img src=x onerror=alert(1)>\n", []string{"<img src=x onerror=alert(1)>"}},
		"too long":                {heading + "- " + strings.Repeat("ä", 300), []string{strings.Repeat("ä", 199) + "…"}},
		"just short enough":       {heading + "- " + strings.Repeat("ä", 200), []string{strings.Repeat("ä", 200)}},
		"other text among them":   {heading + "Hello.\n- \n* Two.\n- One.\n", []string{"One."}},
		"none":                    {"## [0.76.0](https://github.com) (2026-12-30)\n\n### Features\n\n* **app:** a commit title\n- feat: another\n", nil},
		"not at the start":        {"Hello.\n" + heading + "- One.\n", nil},
		"another heading":         {"## What's new in qbs\n- One.\n", nil},
		"no text":                 {"", nil},
	} {
		if got := selfupdate.News(c.notes); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestACheckOffersOnlyANewerRelease(t *testing.T) {
	for _, c := range []struct {
		latest, running string
		newer           bool
	}{
		{"0.76.0", "0.75.0", true},
		{"0.76.0", "0.76.0", false},
		{"0.76.0", "0.77.0", false},
		{"0.76.0", "0.75.1-0.20261229120000-abcdef123456", false},
		{"0.76.0", "dev", false},
		{"", "0.75.0", false},
	} {
		if got := (selfupdate.Check{Latest: c.latest}).Newer(c.running); got != c.newer {
			t.Errorf("%s for %s: %v", c.latest, c.running, got)
		}
	}
}
