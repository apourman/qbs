package domain_test

import (
	"testing"

	skills "github.com/apourman/qbs/core/skills/domain"
)

func TestNormalizeReadsPastWhatWindowsEditorsAdd(t *testing.T) {
	for content, want := range map[string]string{
		// The last header line leaves an empty one, as with plain line ends.
		"---\r\nname: a\r\ndisable-model-invocation: true\r\n---\r\n\r\n# A\r\n": "---\r\nname: a\r\n\r\n---\r\n\r\n# A\r\n",
		"\ufeff---\ndisable-model-invocation: true\nname: a\n---\n":              "\ufeff---\nname: a\n---\n",
		// Nothing to remove: the same bytes come back.
		"\ufeff---\r\nname: a\r\n---\r\ndisable-model-invocation: in the body\r\n": "\ufeff---\r\nname: a\r\n---\r\ndisable-model-invocation: in the body\r\n",
		"\ufeff# No header\r\ndisable-model-invocation: true\r\n":                  "\ufeff# No header\r\ndisable-model-invocation: true\r\n",
		"---\r\ndisable-model-invocation: never closed\r\n":                        "---\r\ndisable-model-invocation: never closed\r\n",
	} {
		if got := string(skills.Normalize([]byte(content))); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", content, got, want)
		}
	}
}
