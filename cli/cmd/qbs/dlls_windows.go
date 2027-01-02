package main

import (
	"os"
	"path/filepath"
	"syscall"
)

// The download that installs qbs is run where it was saved, beside whatever else is there. A
// library that Windows's own libraries ask for by name must come from Windows's folder, not
// from that one, so this is said before any of them is loaded.
func init() {
	const system32 = 0x800 // LOAD_LIBRARY_SEARCH_SYSTEM32
	kernel32 := syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll"))
	_, _, _ = kernel32.NewProc("SetDefaultDllDirectories").Call(system32)
}
