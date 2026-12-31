package data

import (
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
)

// behind is where a sandbox publishes the port of its server. What it runs can answer any name, and
// a browser sends the cookies of a name to every port, so it must not be where qbs or localhost are.
const behind = "127.0.0.2"

// front lets this computer reach the server of a sandbox at address, and by no other name: what
// runs there cannot send the browser to qbs.localhost or localhost at its port and be answered.
func front(address string) (io.Closer, error) {
	at, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(at.Port())
	if err != nil {
		return nil, err
	}
	listeners, err := listen(port)
	if err != nil {
		return nil, err
	}
	silent := log.New(io.Discard, "", 0)
	through := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: "http", Host: net.JoinHostPort(behind, at.Port())})
			r.Out.Host = r.In.Host
		},
		Transport: &http.Transport{DisableCompression: true},
		// Nothing answers in the sandbox, so nothing answers here.
		ErrorHandler: func(http.ResponseWriter, *http.Request, error) { panic(http.ErrAbortHandler) },
		ErrorLog:     silent,
	}
	server := &http.Server{ErrorLog: silent, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Host, at.Host) {
			http.Error(w, "open the project at "+address, http.StatusForbidden)
			return
		}
		through.ServeHTTP(w, r)
	})}
	for _, listener := range listeners {
		go func() { _ = server.Serve(listener) }()
	}
	return server, nil
}

// listen takes port, or a free one for 0, at 127.0.0.1 and at ::1: a browser takes a name under
// localhost for either, so another program at the second would get what is meant for the project.
func listen(port int) ([]net.Listener, error) {
	first, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	second, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(first.Addr().(*net.TCPAddr).Port)))
	if err == nil {
		return []net.Listener{first, second}, nil
	}
	if probe, none := net.Listen("tcp6", "[::1]:0"); none == nil { // there is ::1, and it is taken
		_ = probe.Close()
		_ = first.Close()
		return nil, err
	}
	return []net.Listener{first}, nil
}
