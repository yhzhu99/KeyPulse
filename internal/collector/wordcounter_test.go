package collector

import (
	"testing"
	"time"
)

func signal(at time.Time, class string) WordSignal {
	return WordSignal{At: at, App: "Editor", Class: class}
}

func TestWordCounterWordsAndBackspace(t *testing.T) {
	w := NewWordCounter()
	at := time.Unix(100, 0)
	for _, r := range []string{CharLetter, CharLetter, CharJoiner, CharLetter, CharDigit} {
		w.Process(signal(at, r))
		at = at.Add(time.Millisecond)
	}
	if got := w.Process(signal(at, CharBoundary)); got.EnWords != 1 || got.EnChars != 0 {
		t.Fatalf("hyphenated word: %+v", got)
	}
	for _, r := range []string{CharLetter, CharLetter, CharLetter} {
		w.Process(signal(at, r))
		at = at.Add(time.Millisecond)
	}
	got := w.Process(signal(at, CharBackspace))
	if got.EnChars != -1 {
		t.Fatalf("backspace correction: %+v", got)
	}
	got = w.Process(signal(at.Add(time.Millisecond), CharBoundary))
	if got.EnWords != 1 {
		t.Fatalf("corrected word: %+v", got)
	}
}

func TestWordCounterChineseRimeAndOrdinaryIME(t *testing.T) {
	w := NewWordCounter()
	at := time.Unix(200, 0)
	w.Process(WordSignal{At: at, App: "Editor", Class: CharLetter, IME: true, Rime: true, ChineseMode: true})
	if got := w.Process(WordSignal{At: at.Add(time.Second), App: "Editor", Class: CharBoundary, IME: true, Rime: true, ChineseMode: true}); got.EnWords != 0 {
		t.Fatal(got)
	}
	if got := w.Process(WordSignal{At: at.Add(2 * time.Second), App: "Editor", Class: CharLetter, IME: true}); got.EnWords != 0 || got.EnChars != 0 {
		t.Fatal(got)
	}
	if got := w.Process(WordSignal{At: at.Add(3 * time.Second), App: "Editor", Class: CharBoundary, IME: true}); got.EnWords != 0 {
		t.Fatal(got)
	}
}

func TestWordCounterTimeoutShortcutAndAppSwitch(t *testing.T) {
	w := NewWordCounter()
	at := time.Unix(300, 0)
	w.Process(signal(at, CharLetter))
	w.Process(signal(at.Add(time.Second), CharLetter))
	if got := w.Process(signal(at.Add(4*time.Second), CharOther)); got.EnWords != 1 {
		t.Fatalf("timeout: %+v", got)
	}
	w.Process(signal(at.Add(4*time.Second), CharLetter))
	if got := w.Process(WordSignal{At: at.Add(5 * time.Second), App: "Terminal", Cmd: true, Class: CharLetter}); got.EnWords != 1 {
		t.Fatalf("shortcut flush: %+v", got)
	}
	w.Process(signal(at.Add(6*time.Second), CharLetter))
	if got := w.Process(WordSignal{At: at.Add(7 * time.Second), App: "Browser", Class: CharBoundary}); got.EnWords != 1 {
		t.Fatalf("app switch flush: %+v", got)
	}
}

func TestWordCounterSingleShotIdleTimer(t *testing.T) {
	if got := NewWordCounter().timeout; got != 3*time.Second {
		t.Fatalf("default idle timeout = %v, want 3s", got)
	}
	w := newWordCounterWithTimeout(150 * time.Millisecond)
	if w.idleTimerActive() {
		t.Fatal("fresh counter has an active timer")
	}
	settled := make(chan struct {
		app    string
		counts WordCounts
	}, 4)
	w.SetIdleHandler(func(app string, counts WordCounts) {
		settled <- struct {
			app    string
			counts WordCounts
		}{app, counts}
	})
	w.Process(WordSignal{App: "Editor", Class: CharLetter})
	if !w.idleTimerActive() {
		t.Fatal("pending word did not arm the idle timer")
	}
	time.Sleep(80 * time.Millisecond)
	w.Process(WordSignal{App: "Editor", Class: CharLetter})
	time.Sleep(100 * time.Millisecond)
	select {
	case got := <-settled:
		t.Fatalf("timer was not reset by the second keystroke: %+v", got)
	default:
	}
	select {
	case got := <-settled:
		if got.app != "Editor" || got.counts.EnWords != 1 {
			t.Fatalf("idle settlement = %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("idle timer did not settle pending word")
	}
	if w.idleTimerActive() {
		t.Fatal("timer stayed active after settlement")
	}
	select {
	case got := <-settled:
		t.Fatalf("idle timer fired more than once: %+v", got)
	case <-time.After(350 * time.Millisecond):
	}

	boundary := newWordCounterWithTimeout(150 * time.Millisecond)
	if boundary.idleTimerActive() {
		t.Fatal("fresh counter has an active timer")
	}
	boundary.Process(WordSignal{App: "Editor", Class: CharLetter})
	if !boundary.idleTimerActive() {
		t.Fatal("pending word did not arm timer")
	}
	boundary.Process(WordSignal{App: "Editor", Class: CharBoundary})
	if boundary.idleTimerActive() {
		t.Fatal("boundary left an idle timer armed")
	}
}
