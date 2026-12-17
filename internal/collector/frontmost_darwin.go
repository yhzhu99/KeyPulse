//go:build darwin

package collector

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework CoreGraphics -framework Carbon -framework AppKit -framework Foundation
#include "collector_darwin.h"
*/
import "C"

import (
	"strings"
	"unsafe"
)

// Warmup populates the cached frontmost app and input source synchronously on
// the calling thread so early Rime/keyboard events never observe empty state.
func Warmup() {
	C.kp_warmup_frontmost_state()
}

func FrontmostApp() string {
	var buffer [256]byte
	C.kp_copy_frontmost_app((*C.char)(unsafe.Pointer(&buffer[0])), C.size_t(len(buffer)))
	for i, b := range buffer {
		if b == 0 {
			return strings.TrimSpace(string(buffer[:i]))
		}
	}
	return strings.TrimSpace(string(buffer[:]))
}
