package data

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/apourman/qbs/window/page/domain"
)

// Answer returns what the first line of the contract says. A login shell may print lines of
// its own before it; said gets those. It reads no further, since qbs may go on running.
func Answer(out io.Reader, said io.Writer) (domain.Answer, error) {
	lines := bufio.NewReader(out)
	for {
		text, err := lines.ReadBytes('\n')
		var every struct { // the fields that stay in every contract
			Contract *int
			Problem  string
		}
		if json.Unmarshal(text, &every) == nil && every.Contract != nil {
			var one struct{ Address, Started string }
			_ = json.Unmarshal(text, &one) // another contract may give these other meanings
			return domain.Answer{Contract: *every.Contract, Problem: every.Problem, Address: one.Address, Started: one.Started}, nil
		}
		_, _ = said.Write(text)
		if err != nil {
			return domain.Answer{}, errors.New("qbs gave no address.")
		}
	}
}

// Failure is why there is no line, in the words of what was asked: what came on standard
// output, where wsl.exe puts its own errors, and on standard error, where qbs does.
func Failure(output, errorOutput string) error {
	var words []string
	for _, one := range []string{output, errorOutput} {
		// An older wsl.exe writes two bytes a letter, whatever it is asked.
		if one = strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(one, "\x00", ""), "")); one != "" {
			words = append(words, one)
		}
	}
	if words == nil {
		return errors.New("qbs gave no address.")
	}
	return errors.New(strings.Join(words, "\n"))
}

// Tail keeps the end of what is written to it, since qbs may write for as long as it runs.
type Tail struct {
	lock sync.Mutex
	kept []byte
}

const tail = 4096

func (t *Tail) Write(p []byte) (int, error) {
	t.lock.Lock()
	defer t.lock.Unlock()
	t.kept = append(t.kept, p...)
	if over := len(t.kept) - tail; over > 0 {
		t.kept = append(t.kept[:0], t.kept[over:]...)
	}
	return len(p), nil
}

func (t *Tail) String() string {
	t.lock.Lock()
	defer t.lock.Unlock()
	return string(t.kept)
}
