package data

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	shared "github.com/apourman/qbs/core/shared/data"
)

// Records keeps a file in Dir for each folder, named by a hash of the folder and
// holding the port. Only the user can read them.
type Records struct{ Dir string }

func (r Records) file(folder string) string {
	hash := sha256.Sum256([]byte(folder))
	return filepath.Join(r.Dir, hex.EncodeToString(hash[:]))
}

// Port takes only a port from the file, since it becomes part of an address.
func (r Records) Port(folder string) (string, bool) { return port(r.file(folder)) }

// Ports lists what is recorded for every folder.
func (r Records) Ports() (ports []string) {
	files, _ := os.ReadDir(r.Dir) // none yet
	for _, file := range files {
		if found, ok := port(filepath.Join(r.Dir, file.Name())); ok && !strings.HasPrefix(file.Name(), ".") {
			ports = append(ports, found)
		}
	}
	return ports
}

func port(file string) (string, bool) {
	text, err := shared.ReadFile(file)
	if err != nil {
		return "", false
	}
	port, err := strconv.ParseUint(strings.TrimSpace(string(text)), 10, 16)
	return strconv.FormatUint(port, 10), err == nil && port > 0
}

// Save writes the file whole and then gives it its name, so none is read half written.
func (r Records) Save(folder, port string) error {
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(r.Dir, ".port-") // only the user can read it
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(port + "\n")
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return shared.Rename(file.Name(), r.file(folder))
}

// Hold makes the starts for one folder take turns.
func (r Records) Hold(folder string) (release func()) { return shared.Hold(r.file(folder)) }
