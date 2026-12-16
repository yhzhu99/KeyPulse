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

func TestPopoverView(t *testing.T) {
	s, err := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	popover := &PopoverView{
		Store:      s,
		Permission: func() bool { return true },
	}
	tt := ui.NewTester(popover.View, 340, 430)
	for _, text := range []string{"KeyPulse", "物理击键", "键盘估算字数", "Voxt 语音", "快捷键", "打开完整面板", "暂停/恢复", "同步 Voxt", "退出"} {
		if !tt.HasText(text) {
			t.Fatalf("popover is missing %q: %v", text, tt.Texts())
		}
	}
	exit, ok := tt.Find("退出")
	if !ok || exit.Y+exit.H > 430 {
		t.Fatalf("permission popover exit button is clipped: %+v", exit)
	}
}

func TestHeadlessDashboard(t *testing.T) {
	s, e := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if e != nil {
		t.Fatal(e)
	}
	a := New(s)
	tt := ui.NewTester(a.View, 960, 680)
	if !tt.HasText("KeyPulse") || !tt.HasText("今日键盘") || !tt.HasText("近一年") {
		t.Fatalf("dashboard texts: %v", tt.Texts())
	}
	if e := tt.Click("Voxt 语音"); e != nil {
		t.Fatal(e)
	}
	if a.Metric != "Voxt 语音" {
		t.Fatal(a.Metric)
	}
}

func TestHeatmapFitsWithinMinAndDefaultWindowAndSwitchesYear(t *testing.T) {
	s, err := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Local()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	_ = s.AddKeyboard(now, "Zed", 1)

	for _, width := range []int{840, 960} {
		a := New(s)
		tt := ui.NewTester(a.View, width, 680)
		tt.Frame()

		r, ok := tt.Find(today)
		if !ok {
			t.Fatalf("width=%d: today cell %s not found in heatmap", width, today)
		}
		if r.W > 14 || r.H > 14 {
			t.Fatalf("width=%d: heatmap cell unexpectedly bloated: %+v", width, r)
		}
		if r.X+r.W > float32(width)-18 {
			t.Fatalf("width=%d: today cell %s overflows card edge: %+v", width, today, r)
		}
		if err := tt.Click(yesterday); err != nil {
			t.Fatalf("width=%d: click yesterday %s: %v", width, yesterday, err)
		}
		if a.Selected != yesterday {
			t.Fatalf("width=%d: selected=%q want %q", width, a.Selected, yesterday)
		}
		yearLabel := now.Format("2006")
		if err := tt.Click(yearLabel); err != nil {
			t.Fatalf("width=%d: click year %s: %v", width, yearLabel, err)
		}
		if a.Year != now.Year() {
			t.Fatalf("width=%d: year=%d want %d", width, a.Year, now.Year())
		}
		// Full calendar year (53 weeks) must also fit cleanly without right-side overflow.
		jan1 := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.Local).Format("2006-01-02")
		if _, ok := tt.Find(jan1); !ok {
			t.Fatalf("width=%d: jan1 %s not rendered in year view", width, jan1)
		}
		rTodayYear, ok := tt.Find(today)
		if !ok || rTodayYear.X+rTodayYear.W > float32(width)-18 {
			t.Fatalf("width=%d: year view today cell overflows: ok=%v rect=%+v", width, ok, rTodayYear)
		}
	}
}
