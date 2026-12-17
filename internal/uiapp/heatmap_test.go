package uiapp

import (
	"testing"
	"time"

	"github.com/yhzhu99/KeyPulse/internal/store"
)

func TestCalendarWindowAndFutureClipping(t *testing.T) {
	today := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	cal := buildCalendarWindow(2026, today)
	if cal.weeks != 53 {
		t.Fatalf("2026 should occupy 53 week columns, got %d", cal.weeks)
	}
	if !cal.gridStart.Before(cal.firstDay) || cal.lastDay.Year() != 2026 {
		t.Fatalf("bad calendar: %+v", cal)
	}
	rolling := buildCalendarWindow(0, today)
	if rolling.weeks != 53 || rolling.lastDay.After(today) {
		t.Fatalf("bad rolling calendar: %+v", rolling)
	}
}

func TestMetricValuesRemainSingleDimension(t *testing.T) {
	d := store.DayStats{Keystrokes: 9, Shortcuts: 4, RimeZh: 3, KeyEnWords: 2, VoiceZh: 5, VoiceEnWords: 1}
	cases := map[string]int{"写作产出": 11, "中文字数": 8, "英文词数": 3, "物理击键": 9, "快捷键": 4}
	for metric, want := range cases {
		if got := metricValue(d, metric); got != want {
			t.Fatalf("%s: got %d want %d", metric, got, want)
		}
	}
}
