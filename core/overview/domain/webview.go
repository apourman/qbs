package domain

// WebView is Microsoft's WebView2 Runtime, which qbs's own window shows its page in. Windows 11
// and most of Windows 10 have it. qbs carries none, since no terms to pass it on were found.
type WebView interface {
	// Present reports whether this user can use one.
	Present() (bool, error)
	// Add downloads Microsoft's own installer from Microsoft and runs it for this user.
	Add() error
}

// WebViewTerms is where Microsoft offers the Runtime, with its terms.
const WebViewTerms = "https://developer.microsoft.com/microsoft-edge/webview2/"
