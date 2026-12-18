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
	// Selecting a historical day must update top KPIs from 今日 to 当日 and reflect that day's apps.
	tt.Frame()
	if !tt.HasText("当日中文") || !tt.HasText("当日语音") {
		t.Fatalf("historical selection did not update KPI titles to 当日: texts=%v", tt.Texts())
	}
	if !tt.HasText("WeChat") {
		t.Fatalf("historical selection did not filter Apps card to yesterday's app WeChat: texts=%v", tt.Texts())
	}
}

func TestDashboardTimeScopesAndAppDrillDown(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	now := time.Now().Local()
	yesterday := now.AddDate(0, 0, -1)
	_ = s.AddRimeCommit(now, "Rex", 300, 15, 60)
	_ = s.AddKeystroke(now, "Rex")
	_ = s.AddShortcut(now, "Rex", "⌘C")
	_, _ = s.AddVoiceCounts("v-today", now, "Rex", store.TextCounts{ZhChars: 50, EnWords: 5}, 65_000)
	_ = s.AddRimeCommit(yesterday, "WeChat", 120, 4, 20)
	_ = s.AddKeystroke(yesterday, "WeChat")
	_ = s.AddShortcut(yesterday, "WeChat", "⌘V")

	a := New(s)
	tt := ui.NewTester(a.View, 980, 720)
	if !tt.HasText("今日中文") || !tt.HasText("今日语音") {
		t.Fatalf("missing Today KPI titles: %v", tt.Texts())
	}
	if !tt.HasText("时长 1分5秒 · 快捷键 1") {
		t.Fatalf("missing voice duration and shortcuts detail: %v", tt.Texts())
	}

	// Switch scope to 月 / 年 / 全部 and verify dynamic KPI titles.
	a.Scope = ScopeMonth
	tt.Frame()
	if !tt.HasText("本月中文") || !tt.HasText("本月语音") {
		t.Fatalf("ScopeMonth KPI titles missing: %v", tt.Texts())
	}
	a.Scope = ScopeYear
	tt.Frame()
	if !tt.HasText("今年中文") || !tt.HasText("今年语音") {
		t.Fatalf("ScopeYear KPI titles missing: %v", tt.Texts())
	}
	a.Scope = ScopeAll
	tt.Frame()
	if !tt.HasText("累计中文") || !tt.HasText("累计语音") {
		t.Fatalf("ScopeAll KPI titles missing: %v", tt.Texts())
	}

	// App drill-down: selecting WeChat updates left card to 应用逐日统计 and filters KPIs.
	a.SelectedApp = "WeChat"
	tt.Frame()
	if !tt.HasText("应用逐日统计") || !tt.HasText("应用 · WeChat") {
		t.Fatalf("app drill-down UI missing: %v", tt.Texts())
	}
	if a.cache.appTrend.total == 0 {
		t.Fatalf("expected non-zero app trend total for WeChat")
	}
	// Year scope for an app produces 12 monthly bars.
	a.Scope = ScopeYear
	tt.Frame()
	if len(a.cache.appTrend.bars) != 12 {
		t.Fatalf("ScopeYear app trend bars = %d, want 12", len(a.cache.appTrend.bars))
	}
}

func TestDashboardStalePermissionBannerAndMidnightRollover(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	a := New(s)
	a.KeyboardStatus = func() string { return "需重授" }
	tt := ui.NewTester(a.View, 980, 720)
	if !tt.HasText("打开输入监控") {
		t.Fatalf("missing stale permission banner action: %v", tt.Texts())
	}

	// Midnight rollover advances Selected automatically when following today.
	a.lastTodayKey = "2026-12-18"
	a.Selected = "2026-12-18"
	a.followToday = true
	a.syncTodayRollover("2026-12-19")
	if a.Selected != "2026-12-19" {
		t.Fatalf("midnight rollover did not advance Selected: got %q", a.Selected)
	}
	// Pinned historical date stays pinned across midnight.
	a.selectDate("2026-12-15", "2026-12-19")
	a.syncTodayRollover("2026-12-20")
	if a.Selected != "2026-12-15" {
		t.Fatalf("pinned historical date changed on rollover: got %q", a.Selected)
	}
}

func TestRichTooltipsIncludeFullMultiMetricBreakdown(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	at := time.Date(2026, 12, 17, 14, 10, 0, 0, time.Local)
	_ = s.AddKeystroke(at, "Rex")
	_ = s.AddShortcut(at, "Rex", "⌘A")
	_ = s.AddRimeCommit(at, "Rex", 80, 12, 50)
	_, _ = s.AddVoiceCounts("v-1", at, "Rex", store.TextCounts{ZhChars: 20, EnWords: 3}, 125_000)

	a := New(s)
	a.selectDate("2026-12-17", "2026-12-19")
	tt := ui.NewTester(a.View, 980, 720)
	tt.Frame()

	// Hover hour 14 in the 24h chart and verify rich tooltip data covers all dimensions.
	if a.hourRect.W <= 0 {
		t.Fatalf("hour chart rect empty")
	}
	hx := a.hourRect.X + (14.5/24.0)*a.hourRect.W
	hy := a.hourRect.Y + a.hourRect.H/2
	tt.Move(hx, hy)
	if a.hourHoverIdx != 14 {
		t.Fatalf("hourHoverIdx = %d, want 14", a.hourHoverIdx)
	}
	hc := a.cache.hours
	if hc.stats[14].Keystrokes != 1 || hc.stats[14].Shortcuts != 1 || hc.stats[14].AudioMS != 125_000 {
		t.Fatalf("hour 14 stats incomplete: %+v", hc.stats[14])
	}
	if formatAudioDuration(125_000) != "2分5秒" {
		t.Fatalf("formatAudioDuration(125000) = %q", formatAudioDuration(125_000))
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
