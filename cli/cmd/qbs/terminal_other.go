//go:build !windows

package main

// leaveTerminal does nothing: only Windows opens a terminal for a file that is opened.
func leaveTerminal([]string) {}
