package domain_test

import (
	"strings"
	"testing"

	"github.com/apourman/qbs/app/windows/page/domain"
)

func TestAClickShowsWhatTheAnswerAsksFor(t *testing.T) {
	const address, first, second = "http://qbs.localhost:1/?ticket=2", "2026-12-28T10:00:00Z", "2026-12-28T11:00:00Z"
	answer := func(change func(*domain.Answer)) domain.Answer {
		a := domain.Answer{Contract: 1, Address: address, Started: second}
		change(&a)
		return a
	}
	for name, c := range map[string]struct {
		answer domain.Answer
		shown  string
		page   domain.Page
		says   string // a part of the sentence, where there is one
	}{
		"the first click":                  {answer(func(*domain.Answer) {}), "", domain.Page{Started: second, Address: address}, ""},
		"a qbs started again":              {answer(func(*domain.Answer) {}), first, domain.Page{Started: second, Address: address}, ""},
		"the same qbs":                     {answer(func(*domain.Answer) {}), second, domain.Page{Started: second}, ""},
		"a problem":                        {answer(func(a *domain.Answer) { a.Problem = "Set mirrored." }), "", domain.Page{}, "Set mirrored."},
		"a problem, though the same qbs":   {answer(func(a *domain.Answer) { a.Problem = "Set mirrored." }), second, domain.Page{}, "Set mirrored."},
		"a later contract":                 {answer(func(a *domain.Answer) { a.Contract = 2 }), second, domain.Page{}, "qbs app --icon"},
		"a later contract with a sentence": {answer(func(a *domain.Answer) { a.Contract, a.Problem = 2, "Update me." }), "", domain.Page{}, "Update me."},
		"no address":                       {answer(func(a *domain.Answer) { a.Address = "" }), "", domain.Page{}, "no address"},
		"something else for one":           {answer(func(a *domain.Answer) { a.Address = `C:\Windows\notepad.exe` }), "", domain.Page{}, "no address"},
	} {
		page := c.answer.Page(c.shown)
		says := page.Says
		page.Says = ""
		if page != c.page || (says == "") != (c.says == "") || !strings.Contains(says, c.says) {
			t.Errorf("%s: got %+v saying %q", name, page, says)
		}
	}
}
