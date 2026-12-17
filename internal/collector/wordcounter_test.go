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
