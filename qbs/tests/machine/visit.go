package machine

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
)

// Visit is a qbs app that a test started, as a browser reaches it.
type Visit struct {
	T *testing.T
	// Address is where it listens, and Opened the address it printed.
	Address, Opened string
}

// Browser is a new one, with no cookies. Like a real one it takes any name that
// ends in .localhost for this computer.
func (v *Visit) Browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", v.Address)
	}}}
}

// Get returns the status, text and final address of path in b.
func (v *Visit) Get(b *http.Client, path string) (int, string, string) {
	v.T.Helper()
	if strings.HasPrefix(path, "/") {
		_, port, _ := net.SplitHostPort(v.Address)
		path = "http://qbs.localhost:" + port + path
	}
	req, err := http.NewRequest("GET", path, nil)
	if err != nil {
		v.T.Fatal(err)
	}
	req.Header.Set("Accept", "text/html,*/*")
	res, err := b.Do(req)
	if err != nil {
		v.T.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body), res.Request.URL.String()
}
