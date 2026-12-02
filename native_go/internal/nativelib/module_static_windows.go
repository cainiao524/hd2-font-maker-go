//go:build windows && amd64 && singleexe && cgo

package nativelib

/*
#include "../../native/harfbuzz/bridge.h"
extern unsigned int hd_path_version(void);
extern int hd_path_process(const void*, uint64_t, const void*, void*);
extern void hd_path_free(void*);
*/
import "C"
import (
	"fmt"
	"unsafe"
)

type Module struct{}

func Open(_, name string) (*Module, error) {
	switch name {
	case "hd2harfbuzz.dll", "skia.dll", "hd2skia.dll":
		return &Module{}, nil
	}
	return nil, fmt.Errorf("unknown linked library %q", name)
}
func (m *Module) Release() error { return nil }
func (m *Module) FindProc(name string) (*Proc, error) {
	var addr unsafe.Pointer
	switch name {
	case "hd_path_version":
		addr = C.hd_path_version
	case "hd_path_process":
		addr = C.hd_path_process
	case "hd_path_free":
		addr = C.hd_path_free
	case "hd_hb_version":
		addr = C.hd_hb_version
	case "hd_hb_source_version":
		addr = C.hd_hb_source_version
	case "hd_hb_instance":
		addr = C.hd_hb_instance
	case "hd_hb_subset":
		addr = C.hd_hb_subset
	case "hd_hb_remap":
		addr = C.hd_hb_remap
	case "hd_hb_result_free":
		addr = C.hd_hb_result_free
	case "hd_hb_face_create":
		addr = C.hd_hb_face_create
	case "hd_hb_face_destroy":
		addr = C.hd_hb_face_destroy
	case "hd_hb_draw":
		addr = C.hd_hb_draw
	case "hd_hb_path_free":
		addr = C.hd_hb_path_free
	case "hd_hb_shape":
		addr = C.hd_hb_shape
	case "hd_hb_shape_free":
		addr = C.hd_hb_shape_free
	default:
		return nil, fmt.Errorf("unknown linked function %q", name)
	}
	p := Proc(uintptr(addr))
	return &p, nil
}
