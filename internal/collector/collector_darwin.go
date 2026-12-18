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
	sink               EventSink
	permission         atomic.Bool
	stalePermission    atomic.Bool
	keyDownObserved    atomic.Bool
	rimeWithoutKeyDown atomic.Uint64
	stopped            atomic.Bool
	startOnce          sync.Once
	words              *WordCounter
	isChinese          func() bool
}

var activeCollector *Collector

func New(sink EventSink) *Collector {
	collector := &Collector{sink: sink}
	collector.words = NewWordCounter()
	collector.words.SetIdleHandler(func(app string, counts WordCounts) {
		if collector.stopped.Load() || counts.EnWords == 0 {
			return
		}
		if wordSink, ok := collector.sink.(WordSink); ok {
			wordSink.WordCounts(app, counts)
		}
	})
	collector.permission.Store(true)
	return collector
}

func (collector *Collector) SetChineseMode(fn func() bool) { collector.isChinese = fn }

// ResetWords drops any pending English word state, e.g. when Rime commits
// Chinese text while key events raced ahead of the mode notification.
func (collector *Collector) ResetWords() {
	if collector == nil || collector.words == nil {
		return
	}
	collector.words.Reset()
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
	if sink, ok := collector.sink.(WordSink); ok {
		app, counts := collector.words.FlushIfIdle(time.Now().Add(4 * time.Second))
		if counts.EnWords > 0 {
			sink.WordCounts(app, counts)
		}
	}
	collector.words.Stop()
	C.kp_collector_stop()
}

func (collector *Collector) PermissionRequired() bool {
	return collector.permission.Load() || collector.stalePermission.Load()
}

func (collector *Collector) StalePermission() bool {
	return collector.stalePermission.Load()
}

// MarkRimeActivity records that a live Rime commit arrived from physical
// keyboard typing. If multiple live Rime commits arrive while zero
// kCGEventKeyDown events have ever been observed, macOS TCC Input Monitoring
// is likely holding a stale ad-hoc signature after an app update.
func (collector *Collector) MarkRimeActivity() {
	if collector == nil || collector.keyDownObserved.Load() {
		return
	}
	if collector.rimeWithoutKeyDown.Add(1) >= 2 {
		if !collector.stalePermission.Swap(true) && collector.sink != nil {
			collector.sink.PermissionRequired(true)
		}
	}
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

func (collector *Collector) markUnneededPermission() {
	clearedStale := collector.stalePermission.Swap(false)
	clearedPerm := collector.permission.Swap(false)
	if (clearedStale || clearedPerm) && collector.sink != nil {
		collector.sink.PermissionRequired(false)
	}
}

func (collector *Collector) chineseMode() bool {
	if collector.isChinese == nil {
		return false
	}
	return collector.isChinese()
}

func (collector *Collector) handleRepeatBackspace(ime, squirrel bool, app string) {
	counts := collector.words.Process(WordSignal{
		Class:       CharBackspace,
		IME:         ime,
		Rime:        squirrel,
		ChineseMode: collector.chineseMode(),
		App:         app,
	})
	if counts.EnWords != 0 || counts.EnChars != 0 {
		if wordSink, ok := collector.sink.(WordSink); ok {
			wordSink.WordCounts(app, counts)
		}
	}
}

func (collector *Collector) handleKeyDown(keycode uint16, flags uint64, repeat, secure, ime, squirrel, printable bool, unicodeCount, charClass, directCJKCount int, key, app string) {
	if collector == nil || collector.sink == nil || secure {
		return
	}
	collector.keyDownObserved.Store(true)
	collector.rimeWithoutKeyDown.Store(0)
	collector.markUnneededPermission()
	if repeat {
		if keycode == 51 {
			collector.handleRepeatBackspace(ime, squirrel, app)
		}
		return
	}
	const (
		commandFlag   = 1 << 20
		shiftFlag     = 1 << 17
		alternateFlag = 1 << 19
		controlFlag   = 1 << 18
	)
	cmd := flags&commandFlag != 0
	ctrl := flags&controlFlag != 0
	alt := flags&alternateFlag != 0
	shift := flags&shiftFlag != 0
	event := KeyEvent{
		Key:          key,
		App:          app,
		Printable:    printable,
		IME:          ime,
		SquirrelRime: squirrel,
		Secure:       secure,
		Cmd:          cmd,
		Ctrl:         ctrl,
		Alt:          alt,
		Shift:        shift,
		UnicodeCount: unicodeCount,
	}
	counts := collector.words.Process(WordSignal{
		Class:          className(charClass),
		IME:            event.IME,
		Rime:           event.SquirrelRime,
		ChineseMode:    collector.chineseMode(),
		Cmd:            cmd,
		Ctrl:           ctrl,
		Alt:            alt,
		App:            app,
		DirectCJKCount: directCJKCount,
	})
	event.ZhChars, event.EnWords, event.EnChars = counts.ZhChars, counts.EnWords, counts.EnChars
	collector.sink.Keyboard(event)

	shortcut := ShortcutEvent{
		Key:   key,
		Cmd:   cmd,
		Ctrl:  ctrl,
		Alt:   alt,
		Shift: shift,
		App:   app,
	}
	if IsShortcut(shortcut) {
		collector.sink.Shortcut(shortcut)
	}
}

// handleAuxKey records a modifier press edge or a media key press as one
// physical keystroke. It intentionally bypasses shortcuts and the English
// word state machine, and never clears Input Monitoring warnings because
// media/modifier events can pass through even when keydown taps are blocked.
func (collector *Collector) handleAuxKey(kind int, key, app string) {
	if collector == nil || collector.sink == nil {
		return
	}
	_ = kind
	collector.sink.Keyboard(KeyEvent{Key: key, App: app})
}

//export kpGoEvent
func kpGoEvent(keycode C.uint16_t, flags C.uint64_t, kind C.int, isRepeat C.int, secure C.int, ime C.int, squirrelRime C.int, printable C.int, unicodeCount C.int, charClass C.int, directCJKCount C.int, keyName *C.char, appName *C.char) {
	collector := activeCollector
	if collector == nil || collector.sink == nil {
		return
	}
	key := C.GoString(keyName)
	app := C.GoString(appName)
	switch int(kind) {
	case 1:
		collector.handleKeyDown(uint16(keycode), uint64(flags), isRepeat != 0, secure != 0,
			ime != 0, squirrelRime != 0, printable != 0,
			int(unicodeCount), int(charClass), int(directCJKCount), key, app)
	case 2, 3:
		collector.handleAuxKey(int(kind), key, app)
	}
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

func modifierPressEdge(previous, current uint64) bool {
	return bool(C.kp_modifier_press_edge(C.uint64_t(previous), C.uint64_t(current)))
}

func mediaKeyIsPress(subtype, data1 int64) bool {
	return bool(C.kp_media_key_is_press(C.int64_t(subtype), C.int64_t(data1)))
}

//export kpGoPermission
func kpGoPermission(required C.int) {
	if collector := activeCollector; collector != nil {
		isRequired := required != 0
		collector.permission.Store(isRequired)
		collector.sink.PermissionRequired(isRequired || collector.stalePermission.Load())
	}
}

// Keep unsafe imported for cgo's exported callback ABI on older Go toolchains.
var _ unsafe.Pointer
