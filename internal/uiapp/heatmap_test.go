package uiapp

import (
	"reflect"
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

func TestAvailableYearsStrictlyReflectsActiveData(t *testing.T) {
	today := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)

	// Empty snapshot only shows "近一年" (0).
	empty := store.Snapshot{Days: map[string]store.DayStats{}}
	if got := availableYears(empty, today); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("empty years = %v, want [0]", got)
	}

	// Only 2026 has active data; zero-value 2025 and future 2027 must be excluded.
	only2026 := store.Snapshot{Days: map[string]store.DayStats{
		"2025-11-10": {},
		"2026-12-17": {Keystrokes: 100},
		"2027-01-02": {Keystrokes: 50},
		"2026-12-30": {Keystrokes: 50}, // future date within current year
	}}
	if got := availableYears(only2026, today); !reflect.DeepEqual(got, []int{0, 2026}) {
		t.Fatalf("only2026 years = %v, want [0 2026]", got)
	}

	// Non-contiguous years (2023, 2026) skip empty 2024 and 2025, sorted descending.
	sparse := store.Snapshot{Days: map[string]store.DayStats{
		"2023-05-01": {Shortcuts: 3},
		"2024-06-01": {},
		"2026-01-01": {VoiceZh: 12},
	}}
	if got := availableYears(sparse, today); !reflect.DeepEqual(got, []int{0, 2026, 2023}) {
		t.Fatalf("sparse years = %v, want [0 2026 2023]", got)
	}
}

func TestLatestActiveDayInYearRespectsMetricAndBoundary(t *testing.T) {
	today := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	snap := store.Snapshot{Days: map[string]store.DayStats{
		"2025-03-10": {RimeZh: 40},
		"2025-08-22": {Keystrokes: 500}, // no text output, only keystrokes
		"2026-12-16": {RimeZh: 10},
		"2026-12-25": {RimeZh: 999}, // future date must be ignored
	}}
	if got := latestActiveDayInYear(snap, 2025, "物理击键", today); got != "2025-08-22" {
		t.Fatalf("2025 keystrokes latest = %q, want 2025-08-22", got)
	}
	if got := latestActiveDayInYear(snap, 2025, "写作产出", today); got != "2025-03-10" {
		t.Fatalf("2025 output latest = %q, want 2025-03-10", got)
	}
	if got := latestActiveDayInYear(snap, 2025, "快捷键", today); got != "2025-08-22" {
		t.Fatalf("2025 fallback latest = %q, want 2025-08-22", got)
	}
	if got := latestActiveDayInYear(snap, 2026, "写作产出", today); got != "2026-12-16" {
		t.Fatalf("2026 latest = %q, want 2026-12-16", got)
	}
}
