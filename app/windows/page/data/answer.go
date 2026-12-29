package data

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf16"

	"github.com/apourman/qbs/app/windows/page/domain"
)

// Answer returns what the first line of the contract says. A login shell may print lines of
// its own before it; said gets those. It reads no further, since qbs may go on running.
func Answer(out io.Reader, said io.Writer) (domain.Answer, error) {
	lines := bufio.NewReader(out)
	for {
		text, err := lines.ReadBytes('\n')
		var line struct {
			Contract                  *int
			Problem, Address, Started string
		}
		// Another contract may give a field another meaning, which leaves only that one unread.
		_ = json.Unmarshal(text, &line)
		if line.Contract != nil {
			return domain.Answer{Contract: *line.Contract, Problem: line.Problem, Address: line.Address, Started: line.Started}, nil
		}
		_, _ = said.Write(text)
		if err != nil {
			return domain.Answer{}, errors.New(domain.NoAddress)
		}
	}
}

// Failure is why there is no line, in the words of what was asked: what came on standard
// output, where wsl.exe puts its own errors, and on standard error, where qbs does.
func Failure(output, errorOutput string) error {
	var words []string
	for _, one := range []string{output, errorOutput} {
		if one = strings.TrimSpace(strings.ToValidUTF8(decoded(one), "")); one != "" {
			words = append(words, one)
		}
	}
	if words == nil {
		return errors.New(domain.NoAddress)
	}
	return errors.New(strings.Join(words, "\n"))
}

// decoded returns said as UTF-8. An older wsl.exe writes UTF-16, two bytes a letter,
// whatever it is asked.
func decoded(said string) string {
	if !strings.Contains(said, "\x00") {
		return said
	}
	units := make([]uint16, len(said)/2)
	for i := range units {
		units[i] = uint16(said[2*i]) | uint16(said[2*i+1])<<8
	}
	return string(utf16.Decode(units))
}

// Tail keeps the end of what is written to it, since qbs may write for as long as it runs.
type Tail struct{ kept []byte }

const tail = 4096

func (t *Tail) Write(p []byte) (int, error) {
	t.kept = append(t.kept, p...)
	if over := len(t.kept) - tail; over > 0 {
		t.kept = append(t.kept[:0], t.kept[over:]...)
	}
	return len(p), nil
}

func (t *Tail) String() string { return string(t.kept) }
