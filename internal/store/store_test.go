package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAggregationPersistenceAndDedup(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2026, 1, 2, 14, 0, 0, 0, time.Local)
	_ = s.AddKeystroke(ts, "编辑器")
	_ = s.AddShortcut(ts, "编辑器", "⌘C")
	ok, err := s.AddVoiceCounts("v1", ts, "编辑器", CountText("你好 world"), 1200)
	if err != nil || !ok {
		t.Fatalf("voice %v %v", ok, err)
	}
	ok, _ = s.AddVoiceCounts("v1", ts, "编辑器", TextCounts{ZhChars: 10}, 1)
	if ok {
		t.Fatal("duplicate")
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	x, err := New(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	d := x.Snapshot().Days["2026-01-02"]
	if d.Keystrokes != 1 || d.RimeZh != 0 || d.VoiceZh != 2 || d.VoiceEnWords != 1 || d.Shortcuts != 1 {
		t.Fatalf("bad aggregate %#v", d)
	}
}
func TestStreak(t *testing.T) {
	s, _ := New(filepath.Join(t.TempDir(), "x"))
	now := time.Date(2026, 2, 3, 0, 0, 0, 0, time.Local)
	for i := 0; i < 3; i++ {
		_ = s.AddKeystroke(now.AddDate(0, 0, -i), "")
	}
	if got := s.Streak(now); got != 3 {
		t.Fatal(got)
	}
}
func TestCountText(t *testing.T) {
	c := CountText("你 好 world can't state-of-the-art 123")
	if c.ZhChars != 2 || c.EnWords != 3 || c.EnChars != 25 {
		t.Fatalf("%+v", c)
	}
	c = CountText("𠀀豈 ABC-123")
	if c.ZhChars != 2 || c.EnWords != 1 || c.EnChars != 6 {
		t.Fatalf("extended counts: %+v", c)
	}
}

func TestTodaySummaryZeroAllocAndConsistent(t *testing.T) {
	s, _ := New(filepath.Join(t.TempDir(), "stats.json"))
	at := time.Date(2026, 3, 4, 9, 30, 0, 0, time.Local)
	_ = s.AddKeystroke(at, "编辑器")
	_ = s.AddKeystroke(at, "编辑器")
	_ = s.AddShortcut(at, "编辑器", "⌘C")
	_ = s.AddRimeCommit(at, "编辑器", 3, 2, 10)
	if _, err := s.AddVoiceCounts("voice-1", at, "编辑器", TextCounts{ZhChars: 4, EnWords: 1}, 1000); err != nil {
		t.Fatal(err)
	}
	date := at.Format("2006-01-02")
	got := s.TodaySummary(date)
	day := s.Snapshot().Days[date]
	want := DaySummary{
		OutputTotal:  day.OutputTotal(),
		ZhTotal:      day.ZhTotal(),
		EnWordsTotal: day.EnWordsTotal(),
		Keystrokes:   day.Keystrokes,
		Shortcuts:    day.Shortcuts,
	}
	if got != want {
		t.Fatalf("TodaySummary = %+v, want %+v", got, want)
	}
	if allocs := testing.AllocsPerRun(200, func() { _ = s.TodaySummary(date) }); allocs != 0 {
		t.Fatalf("TodaySummary allocated %v objects per call", allocs)
	}
	missing := s.TodaySummary("1999-01-01")
	if missing != (DaySummary{}) {
		t.Fatalf("missing date summary = %+v", missing)
	}
}

func TestMigratesV1WithoutLegacyOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.json")
	legacy := `{"days":{"2026-01-02":{"keyboard":4,"estimated":99,"voice":20,"shortcuts":2,"hours":[{"keyboard":4,"estimated":99,"voice":20,"shortcuts":2}]}},"shortcuts":{"⌘C":2},"apps":{"Editor":{"Keyboard":4,"Voice":20}},"voxt_ids":{"old":true}}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	snap := s.Snapshot()
	day := snap.Days["2026-01-02"]
	if snap.Version != CurrentVersion || day.Keystrokes != 4 || day.Shortcuts != 2 || day.OutputTotal() != 0 || len(snap.VoxtIDs) != 0 {
		t.Fatalf("migration: %+v", snap)
	}
	if snap.Apps["Editor"].Keystrokes != 4 {
		t.Fatalf("app migration: %+v", snap.Apps)
	}
}
