package uiapp

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

var heatRamps = map[string][]ui.Color{
	"综合输入": {
		ui.RGB(235, 237, 240),
		ui.RGB(198, 228, 214),
		ui.RGB(126, 201, 156),
		ui.RGB(67, 160, 106),
		ui.RGB(32, 112, 72),
	},
	"键盘击键": {
		ui.RGB(235, 237, 240),
		ui.RGB(198, 228, 214),
		ui.RGB(126, 201, 156),
		ui.RGB(67, 160, 106),
		ui.RGB(32, 112, 72),
	},
	"Voxt 语音": {
		ui.RGB(235, 237, 240),
		ui.RGB(202, 204, 240),
		ui.RGB(157, 161, 222),
		ui.RGB(105, 110, 190),
		ui.RGB(66, 70, 143),
	},
	"快捷键": {
		ui.RGB(235, 237, 240),
		ui.RGB(216, 203, 232),
		ui.RGB(181, 153, 207),
		ui.RGB(143, 111, 176),
		ui.RGB(96, 65, 133),
	},
}

func heatLevel(value int) int {
	switch {
	case value <= 0:
		return 0
	case value < 10:
		return 1
	case value < 40:
		return 2
	case value < 100:
		return 3
	default:
		return 4
	}
}

func heatColor(metric string, level int) ui.Color {
	ramp := heatRamps[metric]
	if len(ramp) == 0 {
		ramp = heatRamps["综合输入"]
	}
	if level < 0 {
		level = 0
	}
	if level >= len(ramp) {
		level = len(ramp) - 1
	}
	return ramp[level]
}

func metricValue(day store.DayStats, metric string) int {
	switch metric {
	case "键盘击键":
		return day.Keyboard
	case "Voxt 语音":
		return day.Voice
	case "快捷键":
		return day.Shortcuts
	default:
		return day.Keyboard + day.Voice + day.Shortcuts
	}
}

func mondayOfWeek(day time.Time) time.Time {
	day = day.Local()
	weekday := int(day.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return day.AddDate(0, 0, -(weekday - 1))
}

func weekdayName(day time.Time) string {
	return [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[day.Weekday()]
}

const (
	heatCellSize = 13
	heatCellGap  = 3
	heatLabelW   = 28
)

type monthSpan struct {
	label string
	cols  int
}

func monthSpans(start time.Time, columns int) []monthSpan {
	if columns <= 0 {
		return nil
	}
	var spans []monthSpan
	currentMonth := start.Month()
	spanStart := 0
	for col := 1; col < columns; col++ {
		m := start.AddDate(0, 0, col*7).Month()
		if m != currentMonth {
			spans = append(spans, monthSpan{
				label: fmt.Sprintf("%d月", int(currentMonth)),
				cols:  col - spanStart,
			})
			currentMonth = m
			spanStart = col
		}
	}
	spans = append(spans, monthSpan{
		label: fmt.Sprintf("%d月", int(currentMonth)),
		cols:  columns - spanStart,
	})
	return spans
}

func heatmap(c *ui.Context, snapshot store.Snapshot, metric string, selected *string) {
	now := time.Now().Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	end := mondayOfWeek(today)
	start := end.AddDate(0, 0, -51*7)
	spans := monthSpans(start, 52)
	rangeText := fmt.Sprintf("%s 至 %s", start.Format("2006-01-02"), today.Format("2006-01-02"))

	ui.Column(c).Padding(14).Gap(8).Background(palette.surface).Border(1, palette.border).Radius(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "过去一年").FontSize(14).Bold().TextColor(palette.ink)
			ui.Text(c, rangeText).FontSize(11).TextColor(palette.muted)
			ui.Spacer(c)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "少").FontSize(11).TextColor(palette.muted)
				for level := 0; level < 5; level++ {
					ui.Box(c).Width(11).Height(11).Radius(3).Background(heatColor(metric, level))
				}
				ui.Text(c, "多").FontSize(11).TextColor(palette.muted)
			})
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(heatLabelW).Height(12)
			ui.Row(c).Gap(heatCellGap).Children(func() {
				for idx, span := range spans {
					w := float32(span.cols*heatCellSize + (span.cols-1)*heatCellGap)
					label := span.label
					if idx == 0 && span.cols < 2 {
						label = ""
					}
					ui.Text(c, label).Width(w).SingleLine().FontSize(10).TextColor(palette.muted)
				}
			})
		})
		ui.Row(c).Gap(6).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Gap(heatCellGap).Width(heatLabelW).Children(func() {
				for row := 0; row < 7; row++ {
					label := ""
					if row == 0 {
						label = "周一"
					} else if row == 2 {
						label = "周三"
					} else if row == 4 {
						label = "周五"
					}
					ui.Text(c, label).Height(heatCellSize).SingleLine().FontSize(9).TextColor(palette.muted)
				}
			})
			ui.Column(c).Gap(heatCellGap).Children(func() {
				for row := 0; row < 7; row++ {
					ui.Row(c).Gap(heatCellGap).Children(func() {
						for column := 0; column < 52; column++ {
							day := start.AddDate(0, 0, column*7+row)
							if day.After(today) {
								ui.Box(c).Width(heatCellSize).Height(heatCellSize)
								continue
							}
							key := day.Format("2006-01-02")
							stats := snapshot.Days[key]
							value := metricValue(stats, metric)
							cell := ui.ButtonBase(c).Key(fmt.Sprintf("heat-%d-%d", row, column)).
								Width(heatCellSize).Height(heatCellSize).Radius(3).
								Background(heatColor(metric, heatLevel(value))).
								Label(key).
								Tooltip(fmt.Sprintf("%s（%s）· 击键 %d · Voxt %d 字（%d 秒）· 快捷键 %d 次", key, weekdayName(day), stats.Keyboard, stats.Voice, stats.AudioMS/1000, stats.Shortcuts))
							if key == *selected {
								cell = cell.Border(2, palette.ink)
							}
							if cell.Clicked() {
								*selected = key
							}
						}
					})
				}
			})
		})
	})
}
