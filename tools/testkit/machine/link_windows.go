package machine

import (
	"syscall"
	"time"
)

// touchLink sets when a link itself last changed, which os.Chtimes does for what it leads to.
func touchLink(path string, when time.Time) error {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	const writeAttributes = 0x100
	link, err := syscall.CreateFile(name, writeAttributes, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(link)
	at := syscall.NsecToFiletime(when.UnixNano())
	return syscall.SetFileTime(link, nil, &at, &at)
}
