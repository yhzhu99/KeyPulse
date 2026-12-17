package uiapp

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

func TestPopoverView(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	p := &PopoverView{Store: s, Permission: func() bool { return true }}
	tt := ui.NewTester(p.View, 360, 430)
	for _, text := range []string{"KeyPulse", "今日中文", "今日英文", "物理击键", "快捷键", "打开完整面板", "退出"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %s", text)
		}
	}
	r, ok := tt.Find("退出")
	if !ok || r.Y+r.H > 430 {
		t.Fatalf("clipped %+v", r)
	}
}

func TestHeadlessDashboard(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	a := New(s)
	for _, size := range [][2]int{{960, 680}, {840, 600}} {
		tt := ui.NewTester(a.View, size[0], size[1])
		if !tt.HasText("KeyPulse") || !tt.HasText("今日中文") {
			t.Fatal(tt.Texts())
		}
		for _, label := range []string{"KeyPulse", "今日中文", "快捷键"} {
			r, ok := tt.Find(label)
			if ok && (r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0]) || r.Y+r.H > float32(size[1])) {
				t.Fatalf("%s overflows %dx%d: %+v", label, size[0], size[1], r)
			}
		}
	}
}

func TestYesterdayComparison(t *testing.T) {
	for _, test := range []struct {
		today, yesterday int
		want             string
	}{
		{0, 0, "持平"},
		{3, 0, "新增"},
		{150, 100, "+50%"},
		{50, 100, "-50%"},
	} {
		if got := yesterdayComparison(test.today, test.yesterday); got != test.want {
			t.Fatalf("yesterdayComparison(%d, %d) = %q, want %q", test.today, test.yesterday, got, test.want)
		}
	}
}

func TestPopoverFitsCompactWindow(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "x"))
	p := &PopoverView{Store: s, Permission: func() bool { return true }}
	tt := ui.NewTester(p.View, 360, 430)
	for _, label := range []string{"KeyPulse", "打开完整面板", "顶栏开", "退出"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 360 || r.Y+r.H > 430 {
			t.Fatalf("popover layout %s: %+v", label, r)
		}
	}
}
