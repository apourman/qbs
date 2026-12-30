package data

import "syscall"

// writable reports whether this user may put files in dir, which Windows says to one who
// asks to open it for that.
func writable(dir string) bool {
	const addFile = 0x2 // FILE_ADD_FILE
	name, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return false
	}
	const anyone = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE | syscall.FILE_SHARE_DELETE
	// A folder opens only with FILE_FLAG_BACKUP_SEMANTICS.
	opened, err := syscall.CreateFile(name, addFile, anyone, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return false
	}
	_ = syscall.CloseHandle(opened)
	return true
}
