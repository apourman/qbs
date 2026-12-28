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
