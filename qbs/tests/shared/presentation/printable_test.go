package presentation_test

import (
	"bytes"
	"testing"

	"github.com/apourman/qbs/qbs/shared/presentation"
)

// asTheyAre print as they are: an address, names in other scripts, and emoji,
// the joined ones included.
var asTheyAre = []string{
	"http://127.0.0.1:4318/p/my%20shop/?ticket=1.a-b_c",
	`C:\Users\me\a "quoted" name`,
	"caf\u00e9 \u65e5\u672c\u8a9e\u3000\u540d\u524d \u043f\u0430\u043f\u043a\u0430 \u05e9\u05dc\u05d5\u05dd\u200f",
	"\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645",
	"\U0001F468\u200D\U0001F469\u200D\U0001F467 \u2764\uFE0F \U0001F3F4\U000E0067\U000E0062\U000E007F \U0001FAE9",
}

// steering could move the cursor, change the terminal or reorder the line.
var steering = map[string]string{
	"\x1b[2J":   "?[2J",
	"a\rb":      "a?b",
	"a\bb":      "a?b",
	"\x07\x00":  "??",
	"\x7f":      "?",
	"\u009b2J":  "?2J",
	"\u202egpj": "?gpj",
	"\u2066a":   "?a",
	"a\u2028b":  "a?b",
	"a\x9bb":    "a\ufffdb",
}

func TestPrintableKeepsANameToItsLine(t *testing.T) {
	for _, name := range asTheyAre {
		if got := presentation.Printable(name); got != name {
			t.Errorf("Printable(%q) = %q", name, got)
		}
	}
	for name, want := range steering {
		if got := presentation.Printable(name); got != want {
			t.Errorf("Printable(%q) = %q, want %q", name, got, want)
		}
	}
	if got := presentation.Printable("a\nb\tc"); got != "a?b?c" {
		t.Errorf("Printable kept a line break or a tab: %q", got)
	}
}

func TestTerminalKeepsLineBreaksAndTabs(t *testing.T) {
	check := func(text, want string) {
		t.Helper()
		var out bytes.Buffer
		n, err := presentation.Terminal(&out).Write([]byte(text))
		if err != nil || n != len(text) || out.String() != want {
			t.Errorf("writing %q wrote %q, returned %d, %v", text, out.String(), n, err)
		}
	}
	check("one\n\ttwo\n", "one\n\ttwo\n")
	for _, name := range asTheyAre {
		check(name, name)
	}
	for text, want := range steering {
		check(text, want)
	}
}
