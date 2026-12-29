package domain_test

import (
	"testing"

	"github.com/apourman/qbs/window/links/domain"
)

func TestOnlyTheAddressOfASiteIsOpened(t *testing.T) {
	for _, link := range []domain.Link{
		"https://github.com/me/tool?tab=readme&x=1#top", "http://git.example:3000/me/tool",
		"https://example.com/50%", "https://example.com/a%zz/b%20c?d=100%#%", "https://me%40work:100%@example.com/",
	} {
		if why := link.Refusal(); why != "" {
			t.Errorf("%s was refused: %s", link, why)
		}
	}
	for _, link := range []domain.Link{
		"", "github.com", "/files/page.html", "https://", "https:github.com",
		"file:///C:/Windows/System32/calc.exe", `C:\Windows\System32\calc.exe`, `\\server\share\tool.exe`,
		"javascript:alert(1)", "ms-settings:privacy", "mailto:me@example.com", "ftp://example.com/",
		`https://example.com/?a="b"`, "https://example.com/ calc.exe", "https://example.com/\n",
		"ht%tp://example.com/", "%68ttp://example.com/", "https://exa%mple.com/", "https://%65xample.com/", "https://example.com:8%30/", "https://%/",
	} {
		if link.Refusal() == "" {
			t.Errorf("%q was not refused", link)
		}
	}
}
