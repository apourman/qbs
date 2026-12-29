package data_test

import (
	"io"
	"strings"
	"testing"

	"github.com/apourman/qbs/window/page/data"
)

func TestTheAnswerIsTheFirstLineOfTheContract(t *testing.T) {
	const line = `{"contract":1,"address":"http://qbs.localhost:1/?ticket=1","started":"2026-12-28T10:15:30Z","problem":"","later":[]}` + "\n"
	greeting := "Welcome\n{\"motd\": true}\n[1]\n" + strings.Repeat("long ", 50_000) + "\n"

	// qbs goes on running after the line, so nothing may wait for the end of its output.
	out, qbs := io.Pipe()
	go func() { _, _ = io.WriteString(qbs, greeting+line) }()
	if address, err := data.Answer(out); err != nil || address != "http://qbs.localhost:1/?ticket=1" {
		t.Errorf("got %q, %v", address, err)
	}
	if address, err := data.Answer(strings.NewReader(greeting)); err == nil {
		t.Errorf("no line of the contract, and got %q", address)
	}
}
