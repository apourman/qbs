package data_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// publishes is a sandbox whose server answers at the address it is published at for as long as
// while takes.
type publishes struct {
	shared.Sandboxes
	port  int
	while func()
}

func (p publishes) Run(context.Context, string, shared.SandboxCommand) error {
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.2", strconv.Itoa(p.port)))
	if err != nil {
		return err
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.Host) })}
	go func() { _ = server.Serve(listener) }()
	p.while()
	return server.Close()
}

// A browser sends the cookies of a name to every port, so what runs in a sandbox must get nothing
// that is asked for under a name of qbs's or of another program's.
func TestAProjectAnswersOnlyToItsOwnName(t *testing.T) {
	port, err := data.Stages{}.Port(0)
	if err != nil {
		t.Fatal(err)
	}
	address := lanes.Project{Name: "Harbor", Code: "/harbor"}.Address(port)
	at, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	asked := func() {
		for host, want := range map[string]string{
			at.Host: "200 " + at.Host, "qbs.localhost:" + at.Port(): "403", "localhost:" + at.Port(): "403", "127.0.0.1:" + at.Port(): "403",
		} {
			request, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+at.Port(), nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Host = host
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Errorf("%s: %v", host, err)
				continue
			}
			body, _ := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if got := strconv.Itoa(response.StatusCode) + " " + string(body); !strings.HasPrefix(got, want) {
				t.Errorf("asked for as %s: %s", host, got)
			}
		}
	}
	served := data.Stages{Rooms: data.Rooms{Sandboxes: publishes{port: port, while: asked}}}
	if _, err := served.Run(context.Background(), "a", address, lanes.Served{Port: port}); err != nil {
		t.Fatal(err)
	}
}
