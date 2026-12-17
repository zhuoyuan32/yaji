//go:build darwin

package main

import (
	"syscall"
	"unsafe"
)

// The original stores a note's pin as a one-byte extended attribute named
// "<bundle id>.pin" (Note.loadMetadataFromDisk / addPin), falling back to the
// older com.tw93.miaoyan key. Native writes the same key so both apps see the
// same pins, and reads either.
const (
	pinKey       = "com.zhuozhirong.yaji.pin"
	legacyPinKey = "com.tw93.miaoyan.pin"
)

// isNoAttr reports the "no such attribute" answer of this platform, which
// os.IsNotExist does not recognise on macOS.
func isNoAttr(err error) bool {
	return err == syscall.ENOATTR || err == syscall.ENOENT
}

func getxattr(path, name string, dest []byte) (int, error) {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return 0, err
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return 0, err
	}
	var buf unsafe.Pointer
	if len(dest) > 0 {
		buf = unsafe.Pointer(&dest[0])
	}
	r, _, errno := syscall.Syscall6(syscall.SYS_GETXATTR,
		uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)),
		uintptr(buf), uintptr(len(dest)), 0, 0)
	if errno != 0 {
		return 0, errno
	}
	return int(r), nil
}

func setxattr(path, name string, value []byte) error {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	var buf unsafe.Pointer
	if len(value) > 0 {
		buf = unsafe.Pointer(&value[0])
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_SETXATTR,
		uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)),
		uintptr(buf), uintptr(len(value)), 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func removexattr(path, name string) error {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall(syscall.SYS_REMOVEXATTR,
		uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)), 0)
	if errno != 0 {
		return errno
	}
	return nil
}
