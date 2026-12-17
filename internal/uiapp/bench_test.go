package uiapp

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

func seedBenchDashboard(tb testing.TB, days int) *App {
	tb.Helper()
	s, err := store.New(filepath.Join(tb.TempDir(), "stats.json"))
	if err != nil {
		tb.Fatal(err)
	}
	now := time.Now().Local()
	apps := []string{"Rex", "WeChat", "Zed", "Microsoft Edge", "Typora", "Messages", "Finder", "System Settings", "ChatGPT", "KeyPulse", "Terminal", "Preview", "Notes", "Mail", "Safari"}
	shortcuts := []string{"⌘C", "⌘V", "⌘A", "⌘S", "⌘W", "⌘R", "⌃空格", "⌘K", "⌘1", "⌘2", "⌘D", "⌘X"}
	for d := 0; d < days; d++ {
		day := now.AddDate(0, 0, -d)
		app := apps[d%len(apps)]
		_ = s.AddKeystroke(day, app)
		_ = s.AddRimeCommit(day, app, 150+d%100, 30+d%25, 140)
		_ = s.AddShortcut(day, app, shortcuts[d%len(shortcuts)])
		_, _ = s.AddVoiceCounts(fmt.Sprintf("voxt-%d", d), day, app, store.TextCounts{ZhChars: 45, EnWords: 6}, 3500)
	}
	app := New(s)
	app.AppMode = true
	return app
}

func BenchmarkDashboardFrame(b *testing.B) {
	app := seedBenchDashboard(b, 180)
	tt := ui.NewTester(app.View, 960, 680)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

func BenchmarkPopoverFrame(b *testing.B) {
	app := seedBenchDashboard(b, 180)
	p := &PopoverView{Store: app.Store}
	tt := ui.NewTester(p.View, 360, 430)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}
