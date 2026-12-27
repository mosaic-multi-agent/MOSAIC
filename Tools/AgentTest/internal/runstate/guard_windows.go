package runstate

import "syscall"

// tryGuard takes the guard at path without waiting. It opens the file with no
// sharing, so no second open succeeds until unlock or the end of the process.
func tryGuard(path string) (unlock func(), ok bool) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, false
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, false
	}
	return func() { _ = syscall.CloseHandle(handle) }, true
}
