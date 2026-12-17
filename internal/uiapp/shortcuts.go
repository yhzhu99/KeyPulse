package uiapp

import (
	"fmt"
	"sort"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

func shortcutPanel(c *ui.Context, s store.Snapshot, apps bool) {
	if apps {
		type appRow struct {
			name, key string
			stats     store.AppStats
		}
		rows := make([]appRow, 0, len(s.Apps))
		for key, stats := range s.Apps {
			name := key
			if name == "" {
				name = "未命名应用"
			}
			rows = append(rows, appRow{name, key, stats})
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].stats.OutputTotal() == rows[j].stats.OutputTotal() {
				return rows[i].stats.Keystrokes > rows[j].stats.Keystrokes
			}
			return rows[i].stats.OutputTotal() > rows[j].stats.OutputTotal()
		})
		if len(rows) > 12 {
			rows = rows[:12]
		}
		peak := 1
		for _, row := range rows {
			if output := row.stats.OutputTotal(); output > peak {
				peak = output
			}
		}
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "常用应用").Bold()
			if len(rows) == 0 {
				ui.Text(c, "暂无应用记录").TextColor(palette.muted)
			}
			for _, row := range rows {
				stats := row.stats
				ui.Row(c).Gap(6).Children(func() {
					ui.Text(c, row.name).Width(90)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, fmt.Sprintf("中文 %d · 英文 %d · 击键 %d", stats.ZhChars+stats.VoiceZh, stats.EnWords+stats.VoiceEnWords, stats.Keystrokes)).FontSize(10).TextColor(palette.secondary)
						ui.Progress(c, float64(stats.OutputTotal())/float64(peak)).Grow(1)
					})
				})
			}
		})
		return
	}
	keys := make([]string, 0, len(s.Shortcuts))
	for key := range s.Shortcuts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if s.Shortcuts[keys[i]] == s.Shortcuts[keys[j]] {
			return keys[i] < keys[j]
		}
		return s.Shortcuts[keys[i]] > s.Shortcuts[keys[j]]
	})
	if len(keys) > 12 {
		keys = keys[:12]
	}
	total := 0
	for _, count := range s.Shortcuts {
		total += count
	}
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "高频快捷键 Top 12").Bold()
		if len(keys) == 0 {
			ui.Text(c, "暂无快捷键记录").TextColor(palette.muted)
		}
		for _, key := range keys {
			count := s.Shortcuts[key]
			ratio := float64(0)
			if total > 0 {
				ratio = float64(count) / float64(total)
			}
			ui.Row(c).Gap(6).Children(func() {
				ui.Text(c, key).Width(60)
				ui.Progress(c, ratio).Grow(1)
				ui.Text(c, fmt.Sprintf("%d 次 · %.0f%%", count, ratio*100)).Width(82).TextColor(palette.secondary)
			})
		}
	})
}
