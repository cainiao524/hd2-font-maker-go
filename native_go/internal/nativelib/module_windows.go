//go:build windows && amd64 && !singleexe

package nativelib

import (
	"path/filepath"
	"syscall"
)

type Module struct{ dll *syscall.DLL }

func Open(dir, name string) (*Module, error) {
	dir, e := filepath.Abs(dir)
	if e != nil {
		return nil, e
	}
	x, e := syscall.LoadDLL(filepath.Join(dir, name))
	if e != nil {
		return nil, e
	}
	return &Module{x}, nil
}
func (m *Module) FindProc(name string) (*Proc, error) {
	x, e := m.dll.FindProc(name)
	if e != nil {
		return nil, e
	}
	p := Proc(x.Addr())
	return &p, nil
}
func (m *Module) Release() error { return m.dll.Release() }
