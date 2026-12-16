package uiapp

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

var weekdays = [...]string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}

func weekdayIndex(day time.Time) int {
	weekday := int(day.Weekday())
	if weekday == 0 {
		return 6
	}
	return weekday - 1
}

func metricHourValue(stats store.HourStats, metric string) int {
	switch metric {
	case "键盘击键":
		return stats.Keyboard
	case "Voxt 语音":
		return stats.Voice
	case "快捷键":
		return stats.Shortcuts
	default:
		return stats.Keyboard + stats.Voice + stats.Shortcuts
	}
}

func metricDayValue(day store.DayStats, metric string) int {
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

func hourChart(c *ui.Context, day store.DayStats, metric, date string) {
	peak := 1
	for _, hour := range day.Hours {
		if value := metricHourValue(hour, metric); value > peak {
			peak = value
		}
	}
	ui.Column(c).Gap(7).Children(func() {
		ui.Text(c, fmt.Sprintf("%s · 24 小时分时段", date)).FontSize(14).Bold()
		ui.Row(c).Gap(2).Height(125).AlignItems(ui.End).Children(func() {
			for hour, stats := range day.Hours {
				value := metricHourValue(stats, metric)
				height := float32(value) / float32(peak) * 92
				if value > 0 && height < 3 {
					height = 3
				}
				ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					ui.Box(c).Width(10).Height(height).Background(heatColor(metric, heatLevel(value))).Radius(3).Tooltip(fmt.Sprintf("%02d 时 · %d", hour, value))
					ui.Text(c, fmt.Sprintf("%d", hour)).FontSize(8).TextColor(palette.muted)
				})
			}
		})
	})
}

func matrix(c *ui.Context, snapshot store.Snapshot, metric string) {
	var values [7][24]int
	for date, day := range snapshot.Days {
		parsed, err := time.ParseInLocation("2006-01-02", date, time.Local)
		if err != nil {
			continue
		}
		weekday := weekdayIndex(parsed)
		for hour, stats := range day.Hours {
			values[weekday][hour] += metricHourValue(stats, metric)
		}
	}
	peak := 1
	for _, row := range values {
		for _, value := range row {
			if value > peak {
				peak = value
			}
		}
	}
	ui.Column(c).Gap(7).Children(func() {
		ui.Text(c, "7 × 24 作息热力矩阵").FontSize(14).Bold()
		ui.Row(c).Gap(2).Children(func() {
			ui.Text(c, "").Width(24)
			for hour := 0; hour < 24; hour++ {
				label := ""
				if hour%4 == 0 {
					label = fmt.Sprintf("%d", hour)
				}
				ui.Text(c, label).Width(12).FontSize(8).TextColor(palette.muted)
			}
		})
		for weekday := 0; weekday < len(weekdays); weekday++ {
			ui.Row(c).Gap(2).Height(13).Children(func() {
				ui.Text(c, weekdays[weekday]).Width(24).FontSize(9).TextColor(palette.muted)
				for hour := 0; hour < 24; hour++ {
					value := values[weekday][hour]
					level := 0
					if value > 0 {
						level = (value * 4) / peak
						if level == 0 {
							level = 1
						}
					}
					ui.Box(c).Width(12).Height(12).Radius(2).Background(heatColor(metric, level)).Tooltip(fmt.Sprintf("%s %02d 时 · %d", weekdays[weekday], hour, value))
				}
			})
		}
	})
}
