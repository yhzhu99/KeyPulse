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
	"time"
	"unsafe"
)

type Collector struct {
	sink       EventSink
	permission atomic.Bool
	stopped    atomic.Bool
	startOnce  sync.Once
	words      *WordCounter
	isChinese  func() bool
}

var activeCollector *Collector

func New(sink EventSink) *Collector {
	collector := &Collector{sink: sink, words: NewWordCounter()}
	collector.permission.Store(true)
	return collector
}

func (collector *Collector) SetChineseMode(fn func() bool) { collector.isChinese = fn }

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
		go collector.flushLoop()
	})
	return nil
}

func (collector *Collector) Stop() {
	if collector.stopped.Swap(true) {
		return
	}
	if sink, ok := collector.sink.(WordSink); ok {
		if app, counts := collector.words.FlushIfIdle(time.Now().Add(4 * time.Second)); counts.EnWords > 0 {
			sink.WordCounts(app, counts)
		}
	}
	C.kp_collector_stop()
}

func (collector *Collector) flushLoop() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		if collector.stopped.Load() {
			return
		}
		app, counts := collector.words.FlushIfIdle(time.Now())
		if counts.EnWords == 0 {
			continue
		}
		if sink, ok := collector.sink.(WordSink); ok {
			sink.WordCounts(app, counts)
		}
	}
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
func kpGoEvent(keycode C.uint16_t, flags C.uint64_t, keyDown C.int, secure C.int, ime C.int, squirrelRime C.int, printable C.int, unicodeCount C.int, charClass C.int, directCJKCount C.int, keyName *C.char, appName *C.char) {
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
		SquirrelRime: squirrelRime != 0,
		Secure:       secure != 0,
		Cmd:          cmd,
		Ctrl:         ctrl,
		Alt:          alt,
		Shift:        shift,
		UnicodeCount: int(unicodeCount),
	}
	chineseMode := false
	if collector.isChinese != nil {
		chineseMode = collector.isChinese()
	}
	counts := collector.words.Process(WordSignal{Class: className(int(charClass)), IME: event.IME, Rime: event.SquirrelRime, ChineseMode: chineseMode, Cmd: cmd, Ctrl: ctrl, Alt: alt, App: app, DirectCJKCount: int(directCJKCount)})
	event.ZhChars, event.EnWords, event.EnChars = counts.ZhChars, counts.EnWords, counts.EnChars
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

func className(class int) string {
	switch class {
	case 1:
		return CharLetter
	case 2:
		return CharDigit
	case 3:
		return CharJoiner
	case 4:
		return CharBoundary
	case 5:
		return CharBackspace
	default:
		return CharOther
	}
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
