package uiapp

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

func TestOnSyncCallback(t *testing.T) {
	s, err := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	called := false
	a := New(s)
	a.OnSync = func() (string, error) {
		called = true
		return "同步完成", nil
	}
	tt := ui.NewTester(a.View, 960, 680)
	if err := tt.Click("同步 Voxt"); err != nil {
		t.Fatal(err)
	}
	if !called || a.SyncMessage != "同步完成" {
		t.Fatalf("callback=%v message=%q", called, a.SyncMessage)
	}
}

func TestHeadlessDashboard(t *testing.T) {
	s, e := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if e != nil {
		t.Fatal(e)
	}
	a := New(s)
	tt := ui.NewTester(a.View, 960, 680)
	if !tt.HasText("KeyPulse") || !tt.HasText("今日键盘") || !tt.HasText("过去一年") {
		t.Fatalf("dashboard texts: %v", tt.Texts())
	}
	if e := tt.Click("Voxt 语音"); e != nil {
		t.Fatal(e)
	}
	if a.Metric != "Voxt 语音" {
		t.Fatal(a.Metric)
	}
}

func TestHeatmapFitsWithinWindowAndSelectsToday(t *testing.T) {
	s, err := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := New(s)
	tt := ui.NewTester(a.View, 960, 680)
	tt.Frame()

	today := time.Now().Local().Format("2006-01-02")
	yesterday := time.Now().Local().AddDate(0, 0, -1).Format("2006-01-02")

	r, ok := tt.Find(today)
	if !ok {
		t.Fatalf("today cell %s not found in heatmap", today)
	}
	if r.W > 16 || r.H > 16 {
		t.Fatalf("heatmap cell unexpectedly bloated: %+v", r)
	}
	if r.X+r.W > 960 {
		t.Fatalf("today cell %s overflows 960px window: %+v", today, r)
	}
	if err := tt.Click(yesterday); err != nil {
		t.Fatalf("click yesterday %s: %v", yesterday, err)
	}
	if a.Selected != yesterday {
		t.Fatalf("selected=%q want %q", a.Selected, yesterday)
	}
}
