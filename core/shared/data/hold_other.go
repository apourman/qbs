//go:build !linux && !windows

package data

// Hold does nothing: only Linux and Windows have an icon that two clicks can start twice.
func Hold(string) (release func()) { return func() {} }

// TryHold never finds another, for the same reason.
func TryHold(string) (release func(), busy bool) { return func() {}, false }
