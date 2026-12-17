package uiapp

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

func TestPopoverView(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	p := &PopoverView{Store: s, Permission: func() bool { return true }}
	tt := ui.NewTester(p.View, 360, 408)
	for _, text := range []string{"KeyPulse", "今日中文", "今日英文", "物理击键", "快捷键", "打开完整面板", "退出"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %s", text)
		}
	}
	if tt.HasText("同步") {
		t.Fatalf("manual sync button should be removed from popover: %v", tt.Texts())
	}
	r, ok := tt.Find("退出")
	if !ok || r.Y+r.H > 408 {
		t.Fatalf("clipped %+v", r)
	}
}

func TestHeadlessDashboard(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	now := time.Now().Local()
	for i := 0; i < 20; i++ {
		_ = s.AddRimeCommit(now, fmt.Sprintf("Application Long Name %02d", i), 100+i*10, 10, 40)
		_ = s.AddKeystroke(now, fmt.Sprintf("Application Long Name %02d", i))
	}
	_ = s.AddShortcut(now, "Rex", "⌘A")

	a := New(s)
	for _, size := range [][2]int{{980, 720}, {840, 620}, {1280, 800}} {
		tt := ui.NewTester(a.View, size[0], size[1])
		for _, text := range []string{"KeyPulse", "今日中文", "写作产出", "分时段分布", "常用应用", "快捷键"} {
			if !tt.HasText(text) {
				t.Fatalf("%dx%d missing %q", size[0], size[1], text)
			}
		}
		// Must not render redundant standalone "分布" title or manual sync button.
		for _, txt := range tt.Texts() {
			if txt == "分布" {
				t.Fatalf("%dx%d still has redundant 分布 title", size[0], size[1])
			}
			if txt == "同步 Voxt" || txt == "同步" {
				t.Fatalf("%dx%d still has manual sync control %q", size[0], size[1], txt)
			}
		}
		// Information architecture order: Header < Today KPIs < Metric Segmented Control < Bottom cards.
		rHeader, _ := tt.Find("KeyPulse")
		rKPI, _ := tt.Find("今日中文")
		rMetric, _ := tt.Find("写作产出")
		rBottomL, _ := tt.Find("分时段分布")
		rBottomR, _ := tt.Find("常用应用")
		if !(rHeader.Y < rKPI.Y && rKPI.Y < rMetric.Y && rMetric.Y < rBottomL.Y) {
			t.Fatalf("%dx%d broken vertical IA: header=%.1f kpi=%.1f metric=%.1f bottom=%.1f",
				size[0], size[1], rHeader.Y, rKPI.Y, rMetric.Y, rBottomL.Y)
		}
		// Bottom card headers align on the same horizontal axis.
		if diff := rBottomL.Y - rBottomR.Y; diff < -1 || diff > 1 {
			t.Fatalf("%dx%d bottom cards misaligned vertically: left=%.1f right=%.1f", size[0], size[1], rBottomL.Y, rBottomR.Y)
		}
		// Key landmarks fit inside viewport bounds.
		for _, label := range []string{"KeyPulse", "今日中文", "写作产出", "分时段分布", "常用应用"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0]) || r.Y+r.H > float32(size[1]) {
				t.Fatalf("%s overflows %dx%d: %+v", label, size[0], size[1], r)
			}
		}
	}
}

func TestDashboardDynamicYearsOmitsEmptyYear(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	now := time.Now().Local()
	_ = s.AddKeystroke(now, "Rex")
	a := New(s)
	tt := ui.NewTester(a.View, 980, 720)
	curYear := fmt.Sprintf("%d", now.Year())
	prevYear := fmt.Sprintf("%d", now.Year()-1)
	if !tt.HasText("近一年") || !tt.HasText(curYear) {
		t.Fatalf("missing active year controls: texts=%v", tt.Texts())
	}
	if tt.HasText(prevYear) {
		t.Fatalf("empty previous year %s should not be displayed", prevYear)
	}
}

func TestDashboardReflectsRealVoxtStatus(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	a := New(s)
	a.VoxtStatus = func() string { return "未检测到" }
	tt := ui.NewTester(a.View, 980, 720)
	if !tt.HasText("Voxt · 未检测到") {
		t.Fatalf("missing real Voxt missing status: %v", tt.Texts())
	}
	a.VoxtStatus = func() string { return "正常" }
	tt.Frame()
	if !tt.HasText("Voxt · 正常") {
		t.Fatalf("missing real Voxt normal status: %v", tt.Texts())
	}
}

func TestHeatmapHoverAndClickSelectsDay(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	now := time.Now().Local()
	yesterday := now.AddDate(0, 0, -1)
	_ = s.AddRimeCommit(now, "Rex", 200, 10, 40)
	_ = s.AddRimeCommit(yesterday, "WeChat", 150, 5, 20)

	a := New(s)
	tt := ui.NewTester(a.View, 980, 720)
	tt.Frame()
	if a.heatRect.W <= 0 || a.heatRect.H <= 0 {
		t.Fatalf("heatmap canvas not laid out: %+v", a.heatRect)
	}
	wantKey := yesterday.Format("2006-01-02")
	targetIdx := -1
	for i, cell := range a.cache.heatmap.cells {
		if cell.key == wantKey {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		t.Fatalf("yesterday %s not found in heatmap cells", wantKey)
	}
	col, row := targetIdx/7, targetIdx%7
	rect := a.heatLayout.cellRect(a.heatRect, col, row)
	cx, cy := rect.X+rect.W/2, rect.Y+rect.H/2

	tt.Move(cx, cy)
	if a.heatHoverIdx != targetIdx {
		t.Fatalf("heatHoverIdx = %d, want %d", a.heatHoverIdx, targetIdx)
	}
	tt.ClickAt(cx, cy)
	if a.Selected != wantKey {
		t.Fatalf("Selected after click = %q, want %q", a.Selected, wantKey)
	}
}

func TestYesterdayComparison(t *testing.T) {
	for _, test := range []struct {
		today, yesterday int
		want             string
	}{
		{0, 0, "与昨日持平"},
		{3, 0, "较昨日 +3 次"},
		{4770, 0, "较昨日 +4,770 次"},
		{100, 100, "与昨日持平"},
		{150, 100, "较昨日 +50%"},
		{50, 100, "较昨日 -50%"},
	} {
		if got := yesterdayComparison(test.today, test.yesterday); got != test.want {
			t.Fatalf("yesterdayComparison(%d, %d) = %q, want %q", test.today, test.yesterday, got, test.want)
		}
	}
}

func TestPopoverFitsCompactWindow(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	for _, tc := range []struct {
		perm bool
		h    int
	}{
		{false, 356},
		{true, 408},
	} {
		p := &PopoverView{Store: s, Permission: func() bool { return tc.perm }}
		tt := ui.NewTester(p.View, 360, tc.h)
		for _, label := range []string{"KeyPulse", "打开完整面板", "顶栏开", "退出"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 360 || r.Y+r.H > float32(tc.h) {
				t.Fatalf("popover(perm=%v, h=%d) layout %s: %+v", tc.perm, tc.h, label, r)
			}
		}
	}
}
