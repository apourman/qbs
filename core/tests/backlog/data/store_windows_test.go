package data_test

import (
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"

	"github.com/apourman/qbs/core/backlog/data"
	backlog "github.com/apourman/qbs/core/backlog/domain"
)

// removedButHeld makes path a file that is removed while Windows still holds it, as a claim
// is for a moment after whoever claimed the number lets go of it. Creating it again is then
// refused: access is denied.
func removedButHeld(t *testing.T, path string) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	const remove, dispositionInfo = 0x00010000, 4
	file, err := syscall.CreateFile(name, remove, syscall.FILE_SHARE_DELETE, nil, syscall.CREATE_NEW, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.CloseHandle(file) }) // which is when the file goes
	yes := byte(1)
	mark := syscall.NewLazyDLL("kernel32.dll").NewProc("SetFileInformationByHandle")
	if done, _, err := mark.Call(uintptr(file), dispositionInfo, uintptr(unsafe.Pointer(&yes)), unsafe.Sizeof(yes)); done == 0 {
		t.Fatal(err)
	}
}

func TestAddPassesOverAClaimThatWindowsStillHolds(t *testing.T) {
	s := data.Store{Dir: t.TempDir()}
	removedButHeld(t, filepath.Join(s.Dir, ".001.claim"))
	removedButHeld(t, filepath.Join(s.Dir, ".002.claim"))
	if item, err := s.Add(backlog.Item{"title": "New"}); err != nil || item["id"] != "003-new" {
		t.Errorf("Add() = %q, %v, want 003-new", item["id"], err)
	}
}
