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
	mu      sync.Mutex
	app     string
	classes []string
	alpha   int
	last    time.Time
	timeout time.Duration
}

func NewWordCounter() *WordCounter { return &WordCounter{timeout: 3 * time.Second} }

func (w *WordCounter) Reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.resetLocked()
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

func (w *WordCounter) Process(s WordSignal) WordCounts {
	w.mu.Lock()
	defer w.mu.Unlock()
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

// FlushIfIdle settles a pending word after the three-second inactivity window.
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
	return w.app, out
}

func (w *WordCounter) Flush() WordCounts {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.flushLocked()
}
