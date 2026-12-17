package collector

import (
	"testing"
	"time"
)

func TestNormalizeShortcut(t *testing.T) {
	cases := []struct {
		in   ShortcutEvent
		want string
	}{{ShortcutEvent{Key: "c", Cmd: true}, "⌘C"}, {ShortcutEvent{Key: "1", Cmd: true, Shift: true}, "⌘⇧1"}, {ShortcutEvent{Key: " ", Ctrl: true}, "⌃空格"}}
	for _, x := range cases {
		if got := NormalizeShortcut(x.in); got != x.want {
			t.Errorf("%q != %q", got, x.want)
		}
	}
}
func TestWordCounter(t *testing.T) {
	w := NewWordCounter()
	at := time.Unix(1, 0)
	if x := w.Process(WordSignal{Class: "letter", At: at}); x.EnWords != 0 {
		t.Fatal(x)
	}
	if x := w.Process(WordSignal{Class: "boundary", At: at.Add(time.Millisecond)}); x.EnWords != 1 {
		t.Fatal(x)
	}
	w.Process(WordSignal{Class: "letter", Rime: true, ChineseMode: true, At: at})
	if x := w.Process(WordSignal{Class: "boundary", Rime: true, ChineseMode: true, At: at.Add(time.Millisecond)}); x.EnWords != 0 {
		t.Fatal(x)
	}
}
