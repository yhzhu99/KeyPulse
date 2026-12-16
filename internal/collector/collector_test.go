package collector

import "testing"

func TestNormalizeShortcut(t *testing.T) {
	for _, x := range []struct {
		e    ShortcutEvent
		want string
	}{{ShortcutEvent{Key: "c", Cmd: true}, "⌘C"}, {ShortcutEvent{Key: "1", Cmd: true, Shift: true}, "⌘⇧1"}, {ShortcutEvent{Key: " ", Ctrl: true}, "⌃空格"}} {
		if got := NormalizeShortcut(x.e); got != x.want {
			t.Errorf("%q != %q", got, x.want)
		}
	}
}
func TestEstimates(t *testing.T) {
	if Estimate(KeyEvent{Printable: true}) != 1 {
		t.Fatal()
	}
	if Estimate(KeyEvent{Printable: true, IME: true}) != 0 {
		t.Fatal()
	}
	if Estimate(KeyEvent{Printable: true, Secure: true}) != 0 {
		t.Fatal()
	}
	if EstimateIMECommit("你好 世界") != 4 {
		t.Fatal(EstimateIMECommit("你好 世界"))
	}
}
