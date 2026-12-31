package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

// noTerminal marks the qbs that leaveTerminal started, whose own terminal nobody sees.
const noTerminal = "QBS_NO_TERMINAL"

// leaveTerminal takes away the terminal that Windows opened for what a person starts by
// opening the download or by pressing Uninstall, and that only shows boxes (ADR 0012). It
// lets go of that terminal, does the work in a second qbs whose terminal is never shown, so
// that the programs it starts open none either, and ends as that one did. A qbs started
// from a terminal shares it, and stays.
func leaveTerminal(args []string) {
	if os.Getenv(noTerminal) != "" {
		_ = os.Unsetenv(noTerminal) // not for the qbs that this one opens
		return
	}
	if !onlyBoxes(args) {
		return
	}
	kernel32 := syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll"))
	var programs [2]uint32
	if on, _, _ := kernel32.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&programs[0])), uintptr(len(programs))); on != 1 {
		return
	}
	self, err := os.Executable()
	if err != nil {
		return
	}
	const createNoWindow = 0x08000000
	quiet := exec.Command(self, args...)
	quiet.Env = append(os.Environ(), noTerminal+"=1")
	quiet.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if quiet.Start() != nil {
		return // it goes on here, with the terminal
	}
	_, _, _ = kernel32.NewProc("FreeConsole").Call()
	_ = quiet.Wait()
	os.Exit(quiet.ProcessState.ExitCode())
}
