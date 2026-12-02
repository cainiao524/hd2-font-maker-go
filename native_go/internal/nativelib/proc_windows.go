//go:build windows && amd64

// Package nativelib binds the same C ABI for the portable DLL edition and the
// statically linked edition. Both call only our fixed native font functions.
package nativelib

import "syscall"

type Proc uintptr

//go:uintptrescapes
func (p Proc) Call(args ...uintptr) (uintptr, uintptr, error) {
	return syscall.SyscallN(uintptr(p), args...)
}
