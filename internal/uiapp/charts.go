package uiapp

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
	"time"
)

var weekdays = [...]string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}

func weekdayIndex(d time.Time) int {
	w := int(d.Weekday())
	if w == 0 {
		return 6
	}
	return w - 1
}
func metricHourValue(h store.HourStats, m string) int {
	switch m {
	case "中文字数":
		return h.RimeZh + h.VoiceZh
	case "英文词数":
		return h.KeyEnWords + h.VoiceEnWords
	case "物理击键":
		return h.Keystrokes
	case "快捷键":
		return h.Shortcuts
	default:
		return h.OutputTotal()
	}
}
func hourChart(c *ui.Context, d store.DayStats, m, date string) {
	peak := 1
	for _, h := range d.Hours {
		if v := metricHourValue(h, m); v > peak {
			peak = v
		}
	}
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, fmt.Sprintf("%s · 24 小时分时段", date)).FontSize(13).Bold()
		ui.Row(c).Gap(2).Height(120).AlignItems(ui.End).Children(func() {
			for hour, h := range d.Hours {
				v := metricHourValue(h, m)
				height := float32(v) / float32(peak) * 88
				if v > 0 && height < 3 {
					height = 3
				}
				ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					ui.Box(c).Width(9).Height(height).Background(heatColor(m, scaledDayLevel(v, peak))).Radius(2).Tooltip(fmt.Sprintf("%02d 时 · %d", hour, v))
					ui.Text(c, fmt.Sprintf("%d", hour)).FontSize(8).TextColor(palette.muted)
				})
			}
		})
	})
}
func matrix(c *ui.Context, snapshot store.Snapshot, m string) {
	var v [7][24]int
	for date, d := range snapshot.Days {
		p, e := time.ParseInLocation("2006-01-02", date, time.Local)
		if e != nil {
			continue
		}
		w := weekdayIndex(p)
		for h, x := range d.Hours {
			v[w][h] += metricHourValue(x, m)
		}
	}
	peak := 1
	for _, r := range v {
		for _, x := range r {
			if x > peak {
				peak = x
			}
		}
	}
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "7 × 24 作息热力矩阵").FontSize(13).Bold()
		for w := 0; w < 7; w++ {
			ui.Row(c).Gap(2).Height(13).Children(func() {
				ui.Text(c, weekdays[w]).Width(28).FontSize(9).TextColor(palette.muted)
				for h := 0; h < 24; h++ {
					x := v[w][h]
					ui.Box(c).Grow(1).Height(11).Radius(2).Background(heatColor(m, scaledDayLevel(x, peak))).Tooltip(fmt.Sprintf("%s %02d 时 · %d", weekdays[w], h, x))
				}
			})
		}
	})
}
