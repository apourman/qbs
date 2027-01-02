package machine

import (
	"cmp"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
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
	Later   string // one that came out since, without files, or ""
	Offline bool   // whether GitHub cannot be reached
	Refuses bool   // whether it turns away who asks which release is the latest
	// Asked is each question for the latest release, whole, as it arrived, with the headers
	// in the order of their names.
	Asked []string
	// Sending hears the name of each file before it is sent, and may hold it back.
	Sending func(name string)
	// Halfway is called once half of a file is sent, and may hold back the rest.
	Halfway func(name string)
	// Ways counts the connections that a program tried to make to anywhere else than this
	// computer.
	Ways int
}

func (r *Release) asked(req *http.Request) {
	said, err := httputil.DumpRequest(req, true)
	if err != nil {
		said = []byte(err.Error())
	}
	r.Asked = append(r.Asked, string(said))
}

// TrustNamed is a file for the main package of a qbs that a test builds on Windows, where Go
// asks Windows which certificates to trust, and not SSL_CERT_FILE as on Linux.
const TrustNamed = `package main

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"os"
)

func init() {
	if named, err := os.ReadFile(os.Getenv("SSL_CERT_FILE")); err == nil {
		trusted := x509.NewCertPool()
		trusted.AppendCertsFromPEM(named)
		http.DefaultTransport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: trusted}
	}
}
`

// Releases makes GitHub hold only files as release version. On Windows only a qbs that was
// built with TrustNamed takes it for GitHub.
func Releases(t *testing.T, version string, files map[string]string) *Release {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("macOS alone says which certificates a program trusts, so qbs would not take this for GitHub")
	}
	r := &Release{Files: files, Version: version}
	github := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Host == "api.github.com" && req.URL.Path == "/repos/apourman/qbs/releases/latest" {
			r.asked(req)
			if r.Refuses {
				http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": "v" + cmp.Or(r.Later, r.Version), "body": r.Notes})
			return
		}
		name := strings.TrimPrefix(req.URL.Path, "/apourman/qbs/releases/download/v"+r.Version+"/")
		if r.Sending != nil {
			r.Sending(name)
		}
		file, ok := r.Files[name]
		if !ok {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(file)))
		if r.Halfway != nil {
			_, _ = io.WriteString(w, file[:len(file)/2])
			_ = http.NewResponseController(w).Flush()
			r.Halfway(name)
			file = file[len(file)/2:]
		}
		_, _ = io.WriteString(w, file)
	}))
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "qbs test GitHub"}, DNSNames: []string{"github.com", "api.github.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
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
