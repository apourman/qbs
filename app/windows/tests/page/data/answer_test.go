package data_test

import (
	"encoding/binary"
	"io"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/apourman/qbs/app/windows/page/data"
	"github.com/apourman/qbs/app/windows/page/domain"
)

func TestTheAnswerIsTheFirstLineOfTheContract(t *testing.T) {
	const line = `{"contract":1,"address":"http://qbs.localhost:1/?ticket=1","started":"2026-12-28T10:15:30Z","problem":"","later":[]}` + "\n"
	greeting := "Welcome\n{\"motd\": true}\n[1]\n" + strings.Repeat("long ", 50_000) + "\n"
	want := domain.Answer{Contract: 1, Address: "http://qbs.localhost:1/?ticket=1", Started: "2026-12-28T10:15:30Z"}

	// qbs goes on running after the line, so nothing may wait for the end of its output.
	out, qbs := io.Pipe()
	go func() { _, _ = io.WriteString(qbs, greeting+line) }()
	if answer, err := data.Answer(out, io.Discard); err != nil || answer != want {
		t.Errorf("got %+v, %v", answer, err)
	}
	if answer, err := data.Answer(strings.NewReader(greeting), io.Discard); err == nil {
		t.Errorf("no line of the contract, and got %+v", answer)
	}
}

func TestALaterContractStillGivesItsNumberAndSentence(t *testing.T) {
	const line = `{"contract":2,"address":{"new":"shape"},"started":7,"problem":"Run qbs app --icon again."}`
	answer, err := data.Answer(strings.NewReader(line), io.Discard)
	if want := (domain.Answer{Contract: 2, Problem: "Run qbs app --icon again."}); err != nil || answer != want {
		t.Errorf("got %+v, %v", answer, err)
	}
}

func TestAFailureIsInTheWordsOfWhatWasAsked(t *testing.T) {
	// What wsl.exe says is on standard output, and an older one writes two bytes a letter.
	output := &data.Tail{}
	if _, err := data.Answer(strings.NewReader("N\x00o\x00 \x00s\x00u\x00c\x00h\x00\r\x00\n\x00"), output); err == nil {
		t.Fatal("that was no line of the contract")
	}
	if got := data.Failure(output.String(), "").Error(); got != "No such" {
		t.Errorf("got %q", got)
	}
	var wide []byte // a message in another language is more than ASCII
	for _, unit := range utf16.Encode([]rune("Kein Ger\u00e4t \uc5c6\uc74c\r\n")) {
		wide = binary.LittleEndian.AppendUint16(wide, unit)
	}
	if got := data.Failure(string(wide), "").Error(); got != "Kein Ger\u00e4t \uc5c6\uc74c" {
		t.Errorf("got %q", got)
	}
	if got := data.Failure("Welcome\n", "qbs: no such folder\n").Error(); got != "Welcome\nqbs: no such folder" {
		t.Errorf("got %q", got)
	}
	if got := data.Failure("", " \n").Error(); got != "qbs gave no address." {
		t.Errorf("got %q", got)
	}
}

// The end says why, and qbs may write to standard error for as long as it runs.
func TestOnlyTheEndOfWhatIsWrittenIsKept(t *testing.T) {
	said := &data.Tail{}
	for range 1000 {
		_, _ = io.WriteString(said, strings.Repeat("noise ", 100))
	}
	_, _ = io.WriteString(said, "the reason")
	if got := said.String(); len(got) != 4096 || !strings.HasSuffix(got, "the reason") {
		t.Errorf("kept %d bytes ending %q", len(got), got[len(got)-20:])
	}
}
