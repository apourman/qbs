package machine

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// Release is a GitHub that has one release of qbs, which is the latest, at the real address
// for the programs that the test starts from then on.
type Release struct {
	Files   map[string]string
	Version string // which release that is
	Notes   string // its text
	Offline bool   // whether GitHub cannot be reached
	Refuses bool   // whether it turns away who asks which release is the latest
	// Asked is each question for the latest release: its first line, and then its headers
	// and what else was sent, in the order of their names.
	Asked []string
	// Ways counts the connections that a program tried to make to anywhere else than this
	// computer.
	Ways int
}

func (r *Release) asked(req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	said := req.Method + " " + req.Host + req.URL.RequestURI()
	for _, name := range slices.Sorted(maps.Keys(req.Header)) {
		said += fmt.Sprintf("\n%s: %s", name, strings.Join(req.Header[name], ", "))
	}
	r.Asked = append(r.Asked, said+"\n"+string(body))
}

// Releases makes GitHub hold only files as release version.
func Releases(t *testing.T, version string, files map[string]string) *Release {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("only on Linux can a test name the certificates that a program trusts")
	}
	r := &Release{Files: files, Version: version}
	github := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Host == "api.github.com" && req.URL.Path == "/repos/apourman/qbs/releases/latest" {
			r.asked(req)
			if r.Refuses {
				http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": "v" + r.Version, "body": r.Notes})
			return
		}
		file, ok := r.Files[strings.TrimPrefix(req.URL.Path, "/apourman/qbs/releases/download/v"+r.Version+"/")]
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
	t.Setenv("HTTPS_PROXY", wayToGitHub(t, github, func() bool { r.Ways++; return r.Offline }))
	t.Setenv("NO_PROXY", "")
	return r
}
