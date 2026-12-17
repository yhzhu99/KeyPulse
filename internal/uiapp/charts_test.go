package uiapp

import (
	"fmt"
	"testing"
	"time"
)

func TestMatrixWeekdayOrder(t *testing.T) {
	monday := time.Date(2026, 12, 14, 0, 0, 0, 0, time.Local)
	if weekdayIndex(monday) != 0 || weekdayIndex(monday.AddDate(0, 0, 6)) != 6 {
		t.Fatalf("weekday order is not Monday through Sunday")
	}
	if weekdays[6] != "周日" {
		t.Fatalf("Sunday label: %q", weekdays[6])
	}
}

func TestHeatScaleHasFiveDistinctLevels(t *testing.T) {
	for _, metric := range []string{"写作产出", "中文字数", "英文词数", "物理击键", "快捷键"} {
		levels := make(map[string]bool)
		for level := 0; level < 5; level++ {
			color := heatColor(metric, level)
			levels[fmt.Sprintf("%d/%d/%d/%d", color.R, color.G, color.B, color.A)] = true
		}
		if len(levels) != 5 {
			t.Fatalf("%s has %d heat colors", metric, len(levels))
		}
	}
}
