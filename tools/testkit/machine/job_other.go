//go:build !windows

package machine

// endWithMe is for Windows, where a stand-in runs under another program.
func endWithMe() {}
