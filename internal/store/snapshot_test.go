package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshotIsIndependentDeepCopy(t *testing.T) {
	s, _ := New(filepath.Join(t.TempDir(), "stats.json"))
	at := time.Date(2026, 1, 2, 3, 0, 0, 0, time.Local)
	_ = s.AddShortcut(at, "编辑器", "⌘C")
	snapshot := s.Snapshot()
	snapshot.Days["2026-01-02"] = DayStats{}
	snapshot.Shortcuts["⌘C"] = 0
	fresh := s.Snapshot()
	if fresh.Days["2026-01-02"].Shortcuts != 1 || fresh.Shortcuts["⌘C"] != 1 {
		t.Fatalf("mutation leaked: %+v", fresh)
	}
}
