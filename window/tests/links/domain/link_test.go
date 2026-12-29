package domain_test

import (
	"testing"

	"github.com/apourman/qbs/window/links/domain"
)

func TestOnlyTheAddressOfASiteIsOpened(t *testing.T) {
	for _, link := range []domain.Link{"https://github.com/me/tool?tab=readme&x=1#top", "http://git.example:3000/me/tool"} {
		if why := link.Refusal(); why != "" {
			t.Errorf("%s was refused: %s", link, why)
		}
	}
	for _, link := range []domain.Link{
		"", "github.com", "/files/page.html", "https://", "https:github.com",
		"file:///C:/Windows/System32/calc.exe", `C:\Windows\System32\calc.exe`, `\\server\share\tool.exe`,
		"javascript:alert(1)", "ms-settings:privacy", "mailto:me@example.com", "ftp://example.com/",
		`https://example.com/?a="b"`, "https://example.com/ calc.exe", "https://example.com/\n",
	} {
		if link.Refusal() == "" {
			t.Errorf("%q was not refused", link)
		}
	}
}
