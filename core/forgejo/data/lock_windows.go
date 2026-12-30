package data

import (
	"errors"
	"syscall"
)

// inUse is ERROR_SHARING_VIOLATION: another program has the file open.
const inUse = syscall.Errno(32)

// lock takes the file at path alone, or beside others who do not take it alone, and reports
// whether nobody stands in the way. Windows lets go of it when qbs dies.
func lock(path string, alone bool) (release func(), ok bool, err error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, false, err
	}
	may, others := uint32(syscall.GENERIC_READ), uint32(syscall.FILE_SHARE_READ)
	if alone {
		may, others = syscall.GENERIC_WRITE, 0
	}
	file, err := syscall.CreateFile(name, may, others, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, inUse) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return func() { _ = syscall.CloseHandle(file) }, true, nil
}
