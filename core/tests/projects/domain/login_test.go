package domain_test

import (
	"testing"

	projects "github.com/apourman/qbs/core/projects/domain"
)

func TestTokensGoOnlyWhereNobodyListens(t *testing.T) {
	for address, ok := range map[string]bool{
		"https://git.example.com": true, "https://git.example.com:8443/forge": true, "HTTPS://10.0.0.5": true,
		"http://localhost:3000": true, "http://127.0.0.1": true, "http://[::1]:3000": true,
		"http://git.example.com": false, "http://10.0.0.5:3000": false, "http://localhost.example.com": false, "http://LOCALHOST:3000": false, "http://0.0.0.0:3000": false,
		"": false, "localhost:3000": false, "git.example.com": false, "file:///etc": false, "ssh://localhost": false, "https://": false,
		"https://me:secret@git.example.com": false, "http://localhost@evil.example": false, "http://localhost?@evil.example": false,
		"http://localhost#@evil.example": false, "http://localhost\\@evil.example": false, "https://a\nb": false,
	} {
		if got := projects.AddressRefusal(address); (got == "") != ok {
			t.Errorf("%q: refusal %q, want ok=%v", address, got, ok)
		}
	}
	for token, ok := range map[string]bool{"0123abc": true, "": false, "two words": false, "a\nb": false, "tokén": false} {
		if got := (projects.Login{Address: "https://a", Token: token}).Refusal(); (got == "") != ok {
			t.Errorf("token %q: refusal %q, want ok=%v", token, got, ok)
		}
	}
}

func TestAForgejoOnThisComputerIsOneAtALoopbackAddress(t *testing.T) {
	for address, want := range map[string]bool{
		"http://localhost:3000": true, "http://127.0.0.1:4000": true, "https://[::1]": true,
		"https://code.example.com": false, "http://localhost.example.com": false, "http://192.168.1.2": false, "": false,
	} {
		if got := (projects.Login{Address: address}).OnThisComputer(); got != want {
			t.Errorf("%q is on this computer: %v", address, got)
		}
	}
}
