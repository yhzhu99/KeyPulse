package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestAggregationPersistenceAndDedup(t *testing.T) {
	p := filepath.Join(t.TempDir(), "stats.json")
	s, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2026, 1, 2, 14, 0, 0, 0, time.Local)
	if err = s.AddKeyboard(ts, "编辑器", 3); err != nil {
		t.Fatal(err)
	}
	if err = s.AddShortcut(ts, "编辑器", "⌘C"); err != nil {
		t.Fatal(err)
	}
	ok, err := s.AddVoice("v1", ts, "编辑器", UnicodeCount("你好 world"), 1200)
	if err != nil || !ok {
		t.Fatalf("voice %v %v", ok, err)
	}
	ok, err = s.AddVoice("v1", ts, "编辑器", 10, 1)
	if err != nil || ok {
		t.Fatalf("duplicate %v %v", ok, err)
	}
	if err = s.Flush(); err != nil {
		t.Fatal(err)
	}
	x, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	d := x.Snapshot().Days["2026-01-02"]
	if d.Keyboard != 1 || d.Estimated != 3 || d.Voice != 7 || d.Hours[14].Shortcuts != 1 {
		t.Fatalf("bad aggregate %#v", d)
	}
}
func TestStreak(t *testing.T) {
	s, _ := New(filepath.Join(t.TempDir(), "x"))
	now := time.Date(2026, 2, 3, 0, 0, 0, 0, time.Local)
	for i := 0; i < 3; i++ {
		_ = s.AddKeyboard(now.AddDate(0, 0, -i), "", 1)
	}
	if got := s.Streak(now); got != 3 {
		t.Fatal(got)
	}
}
func TestUnicodeCount(t *testing.T) {
	if got := UnicodeCount("你 好\nworld"); got != 7 {
		t.Fatal(got)
	}
}
