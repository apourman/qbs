// Package domain holds what the Forgejo that comes with qbs is: a code server in a sandbox of
// its own, for this computer alone.
package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Account is the one that qbs makes in its Forgejo. Password is a secret: it goes to that
// Forgejo, and to the user who asks for it.
type Account struct {
	// Port is picked once and stays, since every project saved there names it.
	Port           int
	User, Password string
}

// Address is where the Forgejo of a answers, to this computer only. As a number it shares no
// cookies with another Forgejo of the user's at localhost.
func (a Account) Address() string { return fmt.Sprintf("http://127.0.0.1:%d", a.Port) }

// At reports whether host, as a remote of Git names it, is where the Forgejo of a answers.
func (a Account) At(host string) bool {
	return host == fmt.Sprintf("127.0.0.1:%d", a.Port) || host == fmt.Sprintf("localhost:%d", a.Port)
}

// ErrNone says that no Forgejo that comes with qbs was set up.
var ErrNone = errors.New("the Forgejo that comes with qbs is not set up")

// PasswordRefusal says why password cannot be the account's, or "". Forgejo takes none that is
// shorter.
func PasswordRefusal(password string) string {
	switch {
	case utf8.RuneCountInString(password) < 8:
		return "Choose a password with at least 8 characters."
	case len(password) > 200:
		return "Choose a shorter password."
	case strings.ContainsFunc(password, unicode.IsControl):
		return "Choose a password without line breaks or tabs."
	}
	return ""
}

// OwnRefusal says why qbs starts no Forgejo of its own for a user who connected the one at
// address.
func OwnRefusal(address string) string {
	return fmt.Sprintf("You have connected a Forgejo of your own, at %s, so qbs starts no second one. Disconnect yours first to use the one that comes with qbs.", address)
}

// Use is what the Forgejo takes of this computer now.
type Use struct {
	// MemoryMB is what it uses, and MostMemoryMB what it can take. Both are 0 while it is off.
	MemoryMB, MostMemoryMB int
	// Disk is in bytes, with everything that is saved in it.
	Disk int64
}

// Release is the version of the Forgejo, and how its last update went.
type Release struct {
	Version string
	// Updating is the version that it is updated to right now, or "".
	Updating string
	// Held is the update that did not work, or nil.
	Held *Held
}

// Held is an update that failed. What was saved is as it was before, with the older version.
type Held struct {
	Version string    `json:"version"`
	Since   time.Time `json:"since"`
	Why     string    `json:"why"`
}

// KeepsCopy is how long the copy from before an update stays after it.
const KeepsCopy = 7 * 24 * time.Hour

// UpdateDue reports whether a Forgejo of version is to be updated to newest when it starts next.
// One that failed is tried again a day later, since the reason may have been a computer without
// internet or room. A newer version than newest, from a newer qbs, stays.
func UpdateDue(version, newest string, held *Held, now time.Time) bool {
	if !shared.Released(version) || !shared.Released(newest) || !shared.Older(version, newest) {
		return false
	}
	return held == nil || held.Version != newest || now.Sub(held.Since) >= 24*time.Hour
}

// Server is the Forgejo in its sandbox. Every qbs of the user shares the one.
type Server interface {
	// Account returns the account, or ErrNone until Make has ended well.
	Account() (Account, error)
	// Make makes a new Forgejo with its account, or nothing, and returns that account. It does
	// not run afterwards.
	Make(ctx context.Context) (Account, error)
	// Start has it running for this qbs, and returns once it answers. One that does not run
	// yet is updated first if a newer version came with qbs. It copies what is saved, and goes
	// back to that when the update fails.
	Start(ctx context.Context) error
	// Leave ends it, unless another qbs uses it.
	Leave(ctx context.Context) error
	// HandOver has this qbs use it no more, and leaves it running for the qbs that goes on in
	// its place.
	HandOver()
	// Stop ends it, whoever uses it. What is saved in it stays.
	Stop(ctx context.Context) error
	// Answers reports whether it runs.
	Answers(ctx context.Context) bool
	Use(ctx context.Context) (Use, error)
	// Release returns its version and how the last update went.
	Release() (Release, error)
	// Key makes a key with which qbs can change repositories and what belongs to the user.
	Key(ctx context.Context) (string, error)
	// Knows reports whether the password that qbs keeps is still the right one. The user can
	// change it in Forgejo too.
	Knows(ctx context.Context) (bool, error)
	// ChangePassword changes it there and here, whatever it is now.
	ChangePassword(ctx context.Context, password string) error
}

// Keys holds the key with which qbs is signed in to the Forgejo that it works with.
type Keys interface {
	ConnectedKey() (string, error)
}

// Connected is the Forgejo that qbs works with, which can be the user's own.
type Connected interface {
	// ConnectedAddress returns where it is, or "" when none is connected.
	ConnectedAddress() string
}
