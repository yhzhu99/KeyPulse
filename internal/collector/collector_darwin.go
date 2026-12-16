//go:build darwin

package collector

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework CoreGraphics -framework Carbon -framework AppKit -framework Foundation
#include "collector_darwin.h"
*/
import "C"

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
)

type Collector struct {
	sink       EventSink
	permission atomic.Bool
	stopped    atomic.Bool
	startOnce  sync.Once
	ime        *IMEEstimator
}

var activeCollector *Collector

func New(sink EventSink) *Collector {
	collector := &Collector{sink: sink, ime: NewIMEEstimator()}
	collector.permission.Store(true)
	return collector
}

func (collector *Collector) Start() error {
	collector.startOnce.Do(func() {
		activeCollector = collector
		required := !collector.PreflightPermission()
		collector.permission.Store(required)
		collector.sink.PermissionRequired(required)
		if required {
			collector.RequestPermission()
		}
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			C.kp_collector_run()
		}()
	})
	return nil
}

func (collector *Collector) Stop() {
	if collector.stopped.Swap(true) {
		return
	}
	C.kp_collector_stop()
}

func (collector *Collector) PermissionRequired() bool {
	return collector.permission.Load()
}

func OpenPermissions() {
	C.kp_open_input_monitoring_settings()
}

func (collector *Collector) PreflightPermission() bool {
	return bool(C.kp_preflight_listen_event_access())
}

func (collector *Collector) RequestPermission() {
	C.kp_request_listen_event_access()
}

//export kpGoEvent
func kpGoEvent(keycode C.uint16_t, flags C.uint64_t, keyDown C.int, secure C.int, ime C.int, printable C.int, unicodeCount C.int, keyName *C.char, appName *C.char) {
	collector := activeCollector
	if collector == nil || collector.sink == nil || keyDown == 0 {
		return
	}
	collector.permission.Store(false)
	collector.sink.PermissionRequired(false)
	key := C.GoString(keyName)
	app := C.GoString(appName)
	modifierFlags := uint64(flags)
	const (
		commandFlag   = 1 << 20
		shiftFlag     = 1 << 17
		alternateFlag = 1 << 19
		controlFlag   = 1 << 18
	)
	cmd := modifierFlags&commandFlag != 0
	ctrl := modifierFlags&controlFlag != 0
	alt := modifierFlags&alternateFlag != 0
	shift := modifierFlags&shiftFlag != 0
	event := KeyEvent{
		Key:          key,
		App:          app,
		Printable:    printable != 0,
		IME:          ime != 0,
		Secure:       secure != 0,
		Cmd:          cmd,
		Ctrl:         ctrl,
		Alt:          alt,
		Shift:        shift,
		UnicodeCount: int(unicodeCount),
	}
	event.Estimated = collector.ime.Estimate(IMEInput{
		Key:          key,
		IME:          event.IME,
		UnicodeCount: event.UnicodeCount,
		Cmd:          cmd,
		Ctrl:         ctrl,
		Alt:          alt,
		Secure:       event.Secure,
	})
	collector.sink.Keyboard(event)

	shortcut := ShortcutEvent{
		Key:   key,
		Cmd:   modifierFlags&commandFlag != 0,
		Ctrl:  modifierFlags&controlFlag != 0,
		Alt:   modifierFlags&alternateFlag != 0,
		Shift: modifierFlags&shiftFlag != 0,
		App:   app,
	}
	if IsShortcut(shortcut) {
		collector.sink.Shortcut(shortcut)
	}
	_ = keycode
}

//export kpGoPermission
func kpGoPermission(required C.int) {
	if collector := activeCollector; collector != nil {
		isRequired := required != 0
		collector.permission.Store(isRequired)
		collector.sink.PermissionRequired(isRequired)
	}
}

// Keep unsafe imported for cgo's exported callback ABI on older Go toolchains.
var _ unsafe.Pointer
