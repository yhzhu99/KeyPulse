//go:build darwin

package collector

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework CoreGraphics -framework Carbon -framework AppKit -framework Foundation
#include "collector_darwin.h"
*/
import "C"

import "unsafe"

func FrontmostApp() string {
	buffer := make([]byte, 256)
	C.kp_copy_frontmost_app((*C.char)(unsafe.Pointer(&buffer[0])), C.size_t(len(buffer)))
	for i, b := range buffer {
		if b == 0 {
			return string(buffer[:i])
		}
	}
	return string(buffer)
}
