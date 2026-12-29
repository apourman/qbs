package data

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
)

// Answer returns the address in the first line of the contract. A login shell may print
// lines of its own before it. It reads no further, since qbs may go on running.
func Answer(out io.Reader) (string, error) {
	lines := bufio.NewReader(out)
	for {
		text, err := lines.ReadBytes('\n')
		var line struct {
			Contract *int
			Address  string
		}
		if json.Unmarshal(text, &line) == nil && line.Contract != nil {
			return line.Address, nil
		}
		if err != nil {
			return "", errors.New("qbs gave no address.")
		}
	}
}
