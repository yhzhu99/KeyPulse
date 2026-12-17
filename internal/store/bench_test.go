package store

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func seedBenchStore(tb testing.TB, days int) (*Store, time.Time) {
	tb.Helper()
	s, err := New(filepath.Join(tb.TempDir(), "stats.json"))
	if err != nil {
		tb.Fatal(err)
	}
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.Local)
	apps := []string{"Rex", "WeChat", "Zed", "Microsoft Edge", "Typora", "Messages", "Finder", "System Settings"}
	shortcuts := []string{"⌘C", "⌘V", "⌘A", "⌘S", "⌘W", "⌘Tab", "⌃空格", "⌘K"}
	for d := 0; d < days; d++ {
		day := now.AddDate(0, 0, -d)
		app := apps[d%len(apps)]
		_ = s.AddKeystroke(day, app)
		_ = s.AddRimeCommit(day, app, 120+d%90, 25+d%20, 120)
		_ = s.AddShortcut(day, app, shortcuts[d%len(shortcuts)])
		_, _ = s.AddVoiceCounts(fmt.Sprintf("voxt-%d", d), day, app, TextCounts{ZhChars: 40, EnWords: 5}, 3200)
	}
	return s, now
}

func BenchmarkStoreHotReads(b *testing.B) {
	s, now := seedBenchStore(b, 180)
	today := now.Format("2006-01-02")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.DayComparison(today)
		_ = s.Streak(now)
		_, _ = s.MostUsedShortcut(today)
	}
}

func BenchmarkStoreSave(b *testing.B) {
	s, _ := seedBenchStore(b, 180)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := s.Save(); err != nil {
			b.Fatal(err)
		}
	}
}
