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
	if d.Keystrokes != 1 || d.RimeZh != 0 || d.VoiceZh != 2 || d.VoiceEnWords != 1 || d.Shortcuts != 1 || d.AudioMS != 1200 {
		t.Fatalf("bad aggregate %#v", d)
	}
	dayApp := d.Apps["编辑器"]
	if dayApp.Keystrokes != 1 || dayApp.Shortcuts != 1 || dayApp.VoiceZh != 2 || dayApp.VoiceEnWords != 1 || dayApp.AudioMS != 1200 {
		t.Fatalf("bad per-day app aggregate %#v", dayApp)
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
		AudioMS:      day.AudioMS,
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

func TestCleanupLegacyUnknownAppBucketsPreservesTotals(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.json")
	payload := `{
  "version": 2,
  "days": {"2026-12-17": {"rime_zh": 637, "key_en_words": 8, "voice_zh": 20}},
  "shortcuts": {"⌘C": 3},
  "apps": {
    "未知应用": {"keystrokes": 0, "zh_chars": 637, "en_words": 8, "voice_zh": 0, "voice_en_words": 0},
    "": {"keystrokes": 0, "zh_chars": 0, "en_words": 0, "voice_zh": 20, "voice_en_words": 0},
    "EmptyZeroApp": {"keystrokes": 0, "zh_chars": 0, "en_words": 0, "voice_zh": 0, "voice_en_words": 0},
    "WeChat": {"keystrokes": 100, "zh_chars": 50, "en_words": 2, "voice_zh": 0, "voice_en_words": 0}
  },
  "voxt_ids": {}
}`
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	snap := s.Snapshot()
	if _, exists := snap.Apps["未知应用"]; exists {
		t.Fatalf("legacy 未知应用 was not reclassified: %+v", snap.Apps)
	}
	if _, exists := snap.Apps[""]; exists {
		t.Fatalf("empty app key was not reclassified: %+v", snap.Apps)
	}
	if _, exists := snap.Apps["EmptyZeroApp"]; exists {
		t.Fatalf("zero-activity app was not pruned: %+v", snap.Apps)
	}
	if got := snap.Apps[AppSourceRime]; got.ZhChars != 637 || got.EnWords != 8 || got.Keystrokes != 0 {
		t.Fatalf("Rime bucket = %+v, want zh=637 en=8", got)
	}
	if got := snap.Apps[AppSourceVoxt]; got.VoiceZh != 20 {
		t.Fatalf("Voxt bucket = %+v, want voice_zh=20", got)
	}
	if got := snap.Apps["WeChat"]; got.Keystrokes != 100 || got.ZhChars != 50 {
		t.Fatalf("WeChat altered: %+v", got)
	}
	// Adding a shortcut attributes it to both global and per-day app stats.
	_ = s.AddShortcut(time.Date(2026, 12, 17, 15, 0, 0, 0, time.Local), "GhostApp", "⌘K")
	snapAfter := s.Snapshot()
	if got := snapAfter.Apps["GhostApp"].Shortcuts; got != 1 {
		t.Fatalf("global GhostApp shortcuts = %d, want 1", got)
	}
	if got := snapAfter.Days["2026-12-17"].Apps["GhostApp"].Shortcuts; got != 1 {
		t.Fatalf("per-day GhostApp shortcuts = %d, want 1", got)
	}
}

func TestHotReadsZeroAllocAndGenerationTracking(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.Local)
	g0 := s.Generation()
	_ = s.AddKeystroke(now, "Rex")
	_ = s.AddKeystroke(now.AddDate(0, 0, -1), "Rex")
	_ = s.AddShortcut(now, "Rex", "⌘C")
	if s.Generation() <= g0 {
		t.Fatalf("generation did not advance: %d -> %d", g0, s.Generation())
	}
	today := now.Format("2006-01-02")
	if allocs := testing.AllocsPerRun(200, func() {
		_, _ = s.DayComparison(today)
		_ = s.Streak(now)
		_, _ = s.MostUsedShortcut(today)
	}); allocs != 0 {
		t.Fatalf("hot reads allocated %v objects per call, want 0", allocs)
	}
	view := s.ViewSnapshot()
	if view.Days[today].Keystrokes != 1 || view.Shortcuts["⌘C"] != 1 || view.Apps["Rex"].Keystrokes != 2 {
		t.Fatalf("ViewSnapshot mismatch: %+v", view)
	}
	if view.Days[today].ShortcutCounts["⌘C"] != 1 {
		t.Fatalf("ViewSnapshot omitted per-day ShortcutCounts: %+v", view.Days[today].ShortcutCounts)
	}
	if view.Days[today].Apps["Rex"].Keystrokes != 1 || view.Days[today].Apps["Rex"].Shortcuts != 1 {
		t.Fatalf("ViewSnapshot omitted per-day Apps: %+v", view.Days[today].Apps)
	}
	if len(view.VoxtIDs) != 0 {
		t.Fatalf("ViewSnapshot should omit internal VoxtIDs")
	}
}
