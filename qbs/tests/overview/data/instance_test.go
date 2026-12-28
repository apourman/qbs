package data_test

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/qbs/overview/data"
	overview "github.com/apourman/qbs/qbs/overview/domain"
)

func TestAppTrustsOnlyAnotherQbs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app-key")
	ours := func() (overview.Key, error) { return overviewfiles.Key(path) }
	var got []string
	impostor := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.String()+" "+r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, `{"folder":"/repos","started":"`+time.Now().Format(time.RFC3339)+`"}`)
	})}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = impostor.Serve(listener) }()
	defer impostor.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	if found, ok := (overviewfiles.Instances{Key: ours}).Find(port); ok {
		t.Errorf("took another program for qbs: %+v", found)
	}
	key, err := os.ReadFile(path)
	if err != nil || len(got) == 0 || strings.Contains(strings.Join(got, "\n"), strings.TrimSpace(string(key))) {
		t.Errorf("the other program was asked %q, %v", got, err)
	}
}

// An app that stops may let go of 127.0.0.1 before ::1, and the new one listens at both.
// What still holds ::1 much later is another program, and the app has stopped all the same.
func TestAppStopWaitsForBothAddresses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app-key")
	key, err := overviewfiles.Key(path)
	if err != nil {
		t.Fatal(err)
	}
	ours := func() (overview.Key, error) { return key, nil }
	for name, held := range map[string]time.Duration{"the app": 300 * time.Millisecond, "another program": time.Hour} {
		t.Run(name, func(t *testing.T) {
			second, err := net.Listen("tcp6", "[::1]:0")
			if err != nil {
				t.Skip("this computer has no ::1: ", err)
			}
			defer second.Close()
			_, port, _ := net.SplitHostPort(second.Addr().String())
			first, err := net.Listen("tcp4", "127.0.0.1:"+port)
			if err != nil {
				t.Fatal(err)
			}
			old := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				once, _, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "qbs "), ".")
				w.Header().Set("X-Qbs-Answer", key.Answers(r.Method+" "+r.URL.Path, port, once))
				_ = first.Close()
				time.AfterFunc(held, func() { _ = second.Close() })
			})}
			go func() { _ = old.Serve(first) }()
			defer old.Close()

			if err := (overviewfiles.Instances{Key: ours}).Stop(port); err != nil {
				t.Fatal(err)
			}
			if held == time.Hour {
				return
			}
			freed, err := net.Listen("tcp6", "[::1]:"+port)
			if err != nil {
				t.Fatal("Stop returned while ::1 was still taken: ", err)
			}
			_ = freed.Close()
		})
	}
}
