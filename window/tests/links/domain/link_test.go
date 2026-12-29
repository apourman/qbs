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

func TestQbsIsOneSchemeHostAndPort(t *testing.T) {
	qbs := domain.Qbs{Address: "http://qbs.localhost:4318/?ticket=1"}
	for _, page := range []string{"http://qbs.localhost:4318/", "http://qbs.localhost:4318/p/tool/items/7"} {
		if !qbs.Has(page) {
			t.Errorf("%s is a page of qbs", page)
		}
	}
	for _, page := range []string{
		"", "about:blank", "https://qbs.localhost:4318/", "http://qbs.localhost:4319/", "http://localhost:4318/",
		"http://qbs.localhost:4318@example.com/", "http://qbs.localhost:4318.example.com/", "http://example.com/qbs.localhost:4318/",
	} {
		if qbs.Has(page) {
			t.Errorf("%q is no page of qbs", page)
		}
	}
	if (domain.Qbs{}).Has("") || (domain.Qbs{}).Has("about:blank") {
		t.Error("a page was qbs's before there was an address")
	}
}
