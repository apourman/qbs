package data

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	overview "github.com/apourman/qbs/qbs/overview/domain"
)

// Instance is the qbs app at Address, a host and port. It shares Key with this one.
type Instance struct {
	Address string
	Key     func() (overview.Key, error)
}

var local = http.Client{Timeout: 5 * time.Second}

// Find asks what is at the address. It waits for one that is still starting.
func (i Instance) Find() (overview.Running, bool) {
	res, err := i.ask(http.MethodGet, "/api/app")
	if err != nil {
		return overview.Running{}, false
	}
	defer res.Body.Close()
	var said struct {
		Folder  string    `json:"folder"`
		Started time.Time `json:"started"`
	}
	err = json.NewDecoder(res.Body).Decode(&said)
	return overview.Running{Folder: said.Folder, Started: said.Started}, err == nil && res.StatusCode == http.StatusOK && said.Folder != ""
}

// ask sends a request that only a holder of the key can make, and takes only the
// answer of another. Any program could be at the address, so it is not told the key.
func (i Instance) ask(method, path string) (*http.Response, error) {
	key, err := i.Key()
	if err != nil {
		return nil, err
	}
	_, port, err := net.SplitHostPort(i.Address)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(method, "http://"+i.Address+path, strings.NewReader("{}"))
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
		return nil, errors.New("what answers at " + i.Address + " is not this user's qbs")
	}
	return res, nil
}

// Built returns when this program's file last changed.
func (Instance) Built() time.Time {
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

// Stop returns once the address is free.
func (i Instance) Stop() error {
	res, err := i.ask(http.MethodPost, "/api/stop")
	if err != nil {
		return err
	}
	res.Body.Close()
	for range 50 {
		conn, err := net.Dial("tcp", i.Address)
		if err != nil {
			return nil
		}
		conn.Close()
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("the qbs that runs already does not stop")
}
