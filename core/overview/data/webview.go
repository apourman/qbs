package data

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
)

// WebView implements domain.WebView on Windows.
type WebView struct{ Client *http.Client }

// bootstrapper is Microsoft's own link to the small installer that fetches the Runtime.
const bootstrapper = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

// hasWebView reads the two places where Microsoft's updater names the Runtime's version, that of
// the computer and that of this user.
const hasWebView = `$id = "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
foreach ($key in "HKLM:\SOFTWARE\WOW6432Node\$id", "HKLM:\SOFTWARE\$id", "HKCU:\Software\$id") {
  $version = (Get-ItemProperty -LiteralPath $key -ErrorAction SilentlyContinue).pv
  if ($version -and $version -ne "0.0.0.0") { "yes"; break }
}`

// Present implements domain.WebView.
func (WebView) Present() (bool, error) {
	said, err := powershell(hasWebView)
	return said == "yes", err
}

// signedByMicrosoft fails for a file that Windows does not find signed by Microsoft.
const signedByMicrosoft = `$ErrorActionPreference = "Stop"
$signed = Get-AuthenticodeSignature -LiteralPath $env:QBS_FILE
if ($signed.Status -ne "Valid" -or $signed.SignerCertificate.Subject -notmatch "O=Microsoft Corporation") { throw "the download is not signed by Microsoft" }`

// Add implements domain.WebView. Run without an administrator, Microsoft's installer installs
// for this user.
func (w WebView) Add() error {
	response, err := w.Client.Get(bootstrapper)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Microsoft returned %s", response.Status)
	}
	folder, err := os.MkdirTemp("", "qbs-webview-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	path := filepath.Join(folder, "MicrosoftEdgeWebview2Setup.exe")
	whole, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, whole, 0o755); err != nil {
		return err
	}
	if _, err := powershell(signedByMicrosoft, "QBS_FILE="+path); err != nil {
		return err
	}
	return exec.Command(path, "/install").Run()
}
