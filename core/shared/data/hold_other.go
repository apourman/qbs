//go:build !linux && !windows

package data

// Hold does nothing: only Linux and Windows have an icon that two clicks can start twice.
func Hold(string) (release func()) { return func() {} }
