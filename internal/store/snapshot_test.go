package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshotIsIndependentDeepCopy(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 2, 3, 0, 0, 0, time.Local)
	if err := s.AddShortcut(at, "编辑器", "⌘C"); err != nil {
		t.Fatal(err)
	}
	snapshot := s.Snapshot()
	snapshot.Days["2026-01-02"] = DayStats{}
	snapshot.Shortcuts["⌘C"] = 0
	snapshot.Apps["编辑器"] = AppStats{}
	snapshot.VoxtIDs["new"] = true
	fresh := s.Snapshot()
	if fresh.Days["2026-01-02"].Shortcuts != 1 || fresh.Shortcuts["⌘C"] != 1 || fresh.Apps["编辑器"].Keyboard != 0 || fresh.VoxtIDs["new"] {
		t.Fatalf("snapshot mutation leaked into store: %+v", fresh)
	}
}
