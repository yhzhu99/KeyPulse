package uiapp

import (
	"fmt"
	"sort"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

type shortcutCount struct {
	name  string
	count int
}

func shortcutPanel(c *ui.Context, snapshot store.Snapshot, showApps bool) {
	if showApps {
		applicationTotals := make(map[string]store.AppStats, len(snapshot.Apps))
		for name, stats := range snapshot.Apps {
			if name == "" {
				name = "未命名应用"
			}
			merged := applicationTotals[name]
			merged.Keyboard += stats.Keyboard
			merged.Voice += stats.Voice
			applicationTotals[name] = merged
		}
		applications := make([]string, 0, len(applicationTotals))
		for name := range applicationTotals {
			applications = append(applications, name)
		}
		sort.Slice(applications, func(i, j int) bool {
			left := applicationTotals[applications[i]]
			right := applicationTotals[applications[j]]
			return left.Keyboard+left.Voice > right.Keyboard+right.Voice
		})
		if len(applications) > 12 {
			applications = applications[:12]
		}
		maximum := 1
		for _, stats := range applicationTotals {
			if total := stats.Keyboard + stats.Voice; total > maximum {
				maximum = total
			}
		}
		ui.Column(c).Gap(7).Children(func() {
			ui.Text(c, "常用应用输入分布").FontSize(14).Bold()
			if len(applications) == 0 {
				ui.Text(c, "暂无应用输入记录").FontSize(12).TextColor(palette.muted)
			}
			for _, name := range applications {
				stats := applicationTotals[name]
				total := stats.Keyboard + stats.Voice
				ratio := float64(total) / float64(maximum)
				ui.Row(c).Gap(8).Children(func() {
					ui.Text(c, name).Width(110).FontSize(12)
					ui.Progress(c, ratio).Grow(1)
					ui.Text(c, fmt.Sprintf("键盘 %d · Voxt %d 字", stats.Keyboard, stats.Voice)).Width(125).FontSize(10).TextColor(palette.secondary)
				})
			}
		})
		return
	}

	counts := make([]shortcutCount, 0, len(snapshot.Shortcuts))
	for name, count := range snapshot.Shortcuts {
		counts = append(counts, shortcutCount{name: name, count: count})
	}
	sort.Slice(counts, func(i, j int) bool { return counts[i].count > counts[j].count })
	if len(counts) > 12 {
		counts = counts[:12]
	}
	total := 0
	for _, count := range snapshot.Shortcuts {
		total += count
	}
	ui.Column(c).Gap(7).Children(func() {
		ui.Text(c, "高频快捷键 Top 12").FontSize(14).Bold()
		if len(counts) == 0 {
			ui.Text(c, "暂无快捷键记录").FontSize(12).TextColor(palette.muted)
		}
		for _, item := range counts {
			ratio := float64(0)
			if total > 0 {
				ratio = float64(item.count) / float64(total)
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, item.name).Width(55).FontSize(12).Bold()
				ui.Progress(c, ratio).Grow(1)
				ui.Text(c, fmt.Sprintf("%d 次 · %.0f%%", item.count, ratio*100)).Width(85).FontSize(10).TextColor(palette.secondary)
			})
		}
	})
}
