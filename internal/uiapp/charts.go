package uiapp

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

func hourChart(c *ui.Context, day store.DayStats) {
	peak := 1
	for _, hour := range day.Hours {
		value := hour.Keyboard + hour.Voice + hour.Shortcuts
		if value > peak {
			peak = value
		}
	}
	ui.Column(c).Gap(7).Children(func() {
		ui.Text(c, "当日 24 小时分时段").FontSize(14).Bold()
		ui.Row(c).Gap(2).Height(125).AlignItems(ui.End).Children(func() {
			for hour, stats := range day.Hours {
				value := stats.Keyboard + stats.Voice + stats.Shortcuts
				height := float32(value) / float32(peak) * 92
				if value > 0 && height < 3 {
					height = 3
				}
				ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					ui.Box(c).Width(10).Height(height).Background(palette.emerald).Radius(3).Tooltip(fmt.Sprintf("%02d 时 · %d 次", hour, value))
					ui.Text(c, fmt.Sprintf("%d", hour)).FontSize(8).TextColor(palette.muted)
				})
			}
		})
	})
}

func matrix(c *ui.Context, snapshot store.Snapshot) {
	var values [7][24]int
	for date, day := range snapshot.Days {
		parsed, err := time.ParseInLocation("2006-01-02", date, time.Local)
		if err != nil {
			continue
		}
		weekday := int(parsed.Weekday())
		if weekday == 0 {
			weekday = 6
		} else {
			weekday--
		}
		for hour, stats := range day.Hours {
			values[weekday][hour] += stats.Keyboard + stats.Voice + stats.Shortcuts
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
		for weekday := 0; weekday < 7; weekday++ {
			ui.Row(c).Gap(2).Height(13).Children(func() {
				ui.Text(c, fmt.Sprintf("周%d", weekday+1)).Width(24).FontSize(9).TextColor(palette.muted)
				for hour := 0; hour < 24; hour++ {
					value := values[weekday][hour]
					ui.Box(c).Width(12).Height(12).Radius(2).Background(heatColor("综合输入", heatLevel(value*4/peak))).Tooltip(fmt.Sprintf("周%d %02d 时 · %d 次", weekday+1, hour, value))
				}
			})
		}
	})
}
