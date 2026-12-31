package domain_test

import (
	"testing"

	"github.com/apourman/qbs/core/lanes/domain"
)

func TestWorkNowSaysWhoIsAtWorkAndWhatBecomesOfIt(t *testing.T) {
	for now, want := range map[domain.WorkNow]string{
		{}:                     "",
		{Workers: 1}:           "1 worker is at work. Its work is saved when qbs restarts, and goes on at Carry on.",
		{Chats: 2}:             "2 chats are at work. Their work is saved when qbs restarts, and goes on at Carry on.",
		{Workers: 2, Chats: 1}: "2 workers and 1 chat are at work. Their work is saved when qbs restarts, and goes on at Carry on.",
	} {
		if said := now.Words(); said != want {
			t.Errorf("%+v says %q, want %q", now, said, want)
		}
	}
}
