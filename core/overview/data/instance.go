package data

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// Instances finds the apps that share Key with this one.
type Instances struct {
	Key func() (overview.Key, error)
}

func address(port string) string { return net.JoinHostPort("127.0.0.1", port) }

var local = http.Client{Timeout: 5 * time.Second}

// Find asks what is at port. It waits for one that is still starting.
func (i Instances) Find(port string) (overview.Running, bool) {
	res, err := i.ask(port, http.MethodGet, "/api/app")
	if err != nil {
		return overview.Running{}, false
	}
	defer res.Body.Close()
	var said struct {
		Folder  string    `json:"folder"`
		Started time.Time `json:"started"`
	}
	err = json.NewDecoder(res.Body).Decode(&said)
	folder := said.Folder
	if real, err := filepath.EvalSymlinks(folder); err == nil {
		folder = real
	}
	return overview.Running{Folder: folder, Started: said.Started}, err == nil && res.StatusCode == http.StatusOK && folder != ""
}

// ask sends a request that only a holder of the key can make, and takes only the
// answer of another. Any program could be at port, so it is not told the key.
func (i Instances) ask(port, method, path string) (*http.Response, error) {
	key, err := i.Key()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(method, "http://"+address(port)+path, strings.NewReader("{}"))
	if err != nil {
		return nil, err
	}
	request, once := method+" "+path, rand.Text()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "qbs "+once+"."+key.Asks(request, port, once))
	res, err := local.Do(req)
	if err != nil {
		return nil, err
	}
	if !overview.Same(res.Header.Get("X-Qbs-Answer"), key.Answers(request, port, once)) {
		res.Body.Close()
		return nil, errors.New("what answers at " + address(port) + " is not this user's qbs")
	}
	return res, nil
}

// Built returns when this program's file last changed.
func (Instances) Built() time.Time {
	path, err := os.Executable()
	if err != nil {
		return time.Time{}
	}
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// Stop returns once the port is free, at ::1 too, where an app listens as well and may
// let go later than at 127.0.0.1.
func (i Instances) Stop(port string) error {
	res, err := i.ask(port, http.MethodPost, "/api/stop")
	if err != nil {
		return err
	}
	res.Body.Close()
	for range 50 {
		if !listening(address(port)) && !listening(net.JoinHostPort("::1", port)) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	// An app that has left 127.0.0.1 this long has left ::1, so another program holds
	// it now, and the new app takes another port.
	if !listening(address(port)) {
		return nil
	}
	return errors.New("the qbs that runs already does not stop")
}

// listening reports whether a program takes connections at address.
func listening(address string) bool {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
