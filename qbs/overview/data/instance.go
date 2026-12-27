package data

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	overview "github.com/apourman/qbs/qbs/overview/domain"
)

// Instance is the qbs app at Address, a host and port.
type Instance struct{ Address string }

var local = http.Client{Timeout: 5 * time.Second}

// Find asks what is at the address. It waits for one that is still starting.
func (i Instance) Find() (overview.Running, bool) {
	res, err := local.Get("http://" + i.Address + "/api/app")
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
	res, err := local.Post("http://"+i.Address+"/api/stop", "application/json", strings.NewReader("{}"))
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
