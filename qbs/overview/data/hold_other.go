//go:build !linux

package data

// Hold does nothing: only Linux and WSL have the icon that two clicks can start twice.
func (Records) Hold(string) (release func()) { return func() {} }
