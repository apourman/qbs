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
}

func TestTheWindowKeepsToQbsAndItsOwnPages(t *testing.T) {
	qbs := domain.Qbs{Address: "http://qbs.localhost:4318/?ticket=1"}
	if !qbs.Keeps("http://qbs.localhost:4318/p/tool/") || qbs.Keeps("https://example.com/") || qbs.Keeps("data:text/html,hi") {
		t.Error("it does not keep to qbs")
	}
	own := domain.Qbs{Address: "data:text/html,why"}
	if !own.Keeps("data:text/html,why") || own.Keeps("data:text/html,hi") || own.Has("data:text/html,why") {
		t.Error("it does not keep to its own page, or takes it for qbs's")
	}
	if (domain.Qbs{}).Keeps("") || (domain.Qbs{}).Keeps("about:blank") {
		t.Error("it goes somewhere before there is an address")
	}
}
