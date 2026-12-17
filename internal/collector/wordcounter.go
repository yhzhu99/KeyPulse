package collector

import (
	"sync"
	"time"
)

const (
	CharLetter    = "letter"
	CharDigit     = "digit"
	CharJoiner    = "joiner"
	CharBoundary  = "boundary"
	CharBackspace = "backspace"
	CharOther     = "other"
)

type WordSignal struct {
	Class          string
	IME            bool
	Rime           bool
	ChineseMode    bool
	Cmd, Ctrl, Alt bool
	App            string
	At             time.Time
	DirectCJKCount int
}

type WordCounts struct{ ZhChars, EnWords, EnChars int }

type WordCounter struct {
	mu       sync.Mutex
	app      string
	classes  []string
	alpha    int
	last     time.Time
	timeout  time.Duration
	onIdle   func(app string, counts WordCounts)
	timer    *time.Timer
	deadline time.Time
	stopped  bool
}

func NewWordCounter() *WordCounter {
	return newWordCounterWithTimeout(3 * time.Second)
}

func newWordCounterWithTimeout(timeout time.Duration) *WordCounter {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &WordCounter{timeout: timeout}
}

// SetIdleHandler receives words settled by the single-shot idle timer.
func (w *WordCounter) SetIdleHandler(fn func(app string, counts WordCounts)) {
	w.mu.Lock()
	w.onIdle = fn
	w.mu.Unlock()
}

func (w *WordCounter) Reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.resetLocked()
	w.syncIdleTimerLocked()
}

func (w *WordCounter) resetLocked() {
	w.app = ""
	w.classes = nil
	w.alpha = 0
	w.last = time.Time{}
}

func (w *WordCounter) flushLocked() WordCounts {
	out := WordCounts{}
	if w.alpha > 0 && len(w.classes) > 0 {
		out.EnWords = 1
	}
	w.classes = nil
	w.alpha = 0
	return out
}

func (w *WordCounter) hasPendingLocked() bool { return len(w.classes) > 0 }

// syncIdleTimerLocked keeps exactly one single-shot timer alive while a word
// is pending and none while the counter is idle.
func (w *WordCounter) syncIdleTimerLocked() {
	if w.stopped || !w.hasPendingLocked() {
		if w.timer != nil {
			w.timer.Stop()
			w.timer = nil
		}
		w.deadline = time.Time{}
		return
	}
	w.deadline = time.Now().Add(w.timeout)
	if w.timer == nil {
		var timer *time.Timer
		timer = time.AfterFunc(w.timeout, func() { w.idleTimerFired(timer) })
		w.timer = timer
		return
	}
	w.timer.Reset(w.timeout)
}

func (w *WordCounter) idleTimerFired(timer *time.Timer) {
	w.mu.Lock()
	if w.stopped || w.timer != timer || !w.hasPendingLocked() {
		w.mu.Unlock()
		return
	}
	now := time.Now()
	if now.Before(w.deadline) {
		// A keystroke reset the timer while this callback was queued.
		w.mu.Unlock()
		return
	}
	out := w.flushLocked()
	app := w.app
	w.last = now
	w.timer = nil
	w.deadline = time.Time{}
	handler := w.onIdle
	w.mu.Unlock()
	if handler != nil && (out.EnWords > 0 || out.EnChars != 0) {
		handler(app, out)
	}
}

func (w *WordCounter) Process(s WordSignal) WordCounts {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := w.processLocked(s)
	w.syncIdleTimerLocked()
	return out
}

func (w *WordCounter) processLocked(s WordSignal) WordCounts {
	at := s.At
	if at.IsZero() {
		at = time.Now()
	}
	out := WordCounts{}
	if !w.last.IsZero() && at.Sub(w.last) >= w.timeout {
		out = w.flushLocked()
	}
	w.last = at
	if s.App != "" && w.app != "" && s.App != w.app {
		flushed := w.flushLocked()
		out.EnWords += flushed.EnWords
	}
	if s.App != "" {
		w.app = s.App
	}
	if s.Cmd || s.Ctrl || s.Alt {
		flushed := w.flushLocked()
		out.EnWords += flushed.EnWords
		return out
	}
	if !s.Rime && s.DirectCJKCount > 0 {
		out.ZhChars += s.DirectCJKCount
	}
	if s.IME && !s.Rime {
		w.classes = nil
		w.alpha = 0
		return out
	}
	if s.Rime && s.ChineseMode {
		w.classes = nil
		w.alpha = 0
		return out
	}
	switch s.Class {
	case CharLetter:
		w.classes = append(w.classes, s.Class)
		w.alpha++
		out.EnChars++
	case CharDigit:
		w.classes = append(w.classes, s.Class)
		out.EnChars++
	case CharJoiner:
		if len(w.classes) > 0 {
			w.classes = append(w.classes, s.Class)
		}
	case CharBackspace:
		if len(w.classes) > 0 {
			last := w.classes[len(w.classes)-1]
			w.classes = w.classes[:len(w.classes)-1]
			if last == CharLetter {
				w.alpha--
			}
			if last == CharLetter || last == CharDigit {
				out.EnChars--
			}
		}
	case CharBoundary:
		flushed := w.flushLocked()
		out.EnWords += flushed.EnWords
	}
	return out
}

// FlushIfIdle settles a pending word after the inactivity window.
func (w *WordCounter) FlushIfIdle(at time.Time) (string, WordCounts) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if at.IsZero() {
		at = time.Now()
	}
	if w.last.IsZero() || at.Sub(w.last) < w.timeout {
		return "", WordCounts{}
	}
	out := w.flushLocked()
	w.last = at
	w.syncIdleTimerLocked()
	return w.app, out
}

func (w *WordCounter) Flush() WordCounts {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := w.flushLocked()
	w.syncIdleTimerLocked()
	return out
}

// Stop cancels any pending idle timer.
func (w *WordCounter) Stop() {
	w.mu.Lock()
	w.stopped = true
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	w.deadline = time.Time{}
	w.mu.Unlock()
}

func (w *WordCounter) idleTimerActive() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.timer != nil
}
