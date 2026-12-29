package machine

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Release is a GitHub that has one release of qbs, which is the latest, at the real address
// for the programs that the test starts from then on.
type Release struct {
	Files   map[string]string
	Offline bool // whether GitHub cannot be reached
}

// Releases makes GitHub hold only files as release version.
func Releases(t *testing.T, version string, files map[string]string) *Release {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("only on Linux can a test name the certificates that a program trusts")
	}
	r := &Release{Files: files}
	github := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Host == "api.github.com" && req.URL.Path == "/repos/apourman/qbs/releases/latest" {
			_, _ = io.WriteString(w, `{"tag_name":"v`+version+`"}`)
			return
		}
		file, ok := r.Files[strings.TrimPrefix(req.URL.Path, "/apourman/qbs/releases/download/v"+version+"/")]
		if !ok {
			http.NotFound(w, req)
			return
		}
		_, _ = io.WriteString(w, file)
	}))
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"github.com", "api.github.com"}, NotAfter: time.Now().Add(time.Hour)}
	signed, err := x509.CreateCertificate(rand.Reader, cert, cert, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	github.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{signed}, PrivateKey: key}}}
	github.StartTLS()
	t.Cleanup(github.Close)
	trusted := filepath.Join(t.TempDir(), "github.pem")
	if err := os.WriteFile(trusted, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: signed}), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", trusted)
	t.Setenv("HTTPS_PROXY", wayToGitHub(t, github, func() bool { return r.Offline }))
	t.Setenv("NO_PROXY", "")
	return r
}
