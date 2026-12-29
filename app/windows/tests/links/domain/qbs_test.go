package domain_test

import (
	"testing"

	"github.com/apourman/qbs/app/windows/links/domain"
)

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
