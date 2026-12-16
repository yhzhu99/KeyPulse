package uiapp

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

// PopoverView is the compact menu-bar summary. It deliberately shares Store
// and the same native widgets as the full dashboard.
type PopoverView struct {
	Store           *store.Store
	Permission      func() bool
	OpenPermissions func()
	OpenDashboard   func()
	Paused          func() bool
	OnPause         func()
	OnSync          func() (string, error)
	OnQuit          func()
	SyncMessage     string
}

func (popover *PopoverView) View(c *ui.Context) {
	todayKey := time.Now().Format("2006-01-02")
	today, yesterday := popover.Store.DayComparison(todayKey)
	mostUsed, mostUsedCount := popover.Store.MostUsedShortcut(todayKey)
	ui.Scroll(c).Fill().Background(palette.surface).Children(func() {
		ui.Column(c).Padding(16).Gap(10).Radius(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "KeyPulse").FontSize(18).Bold().TextColor(palette.ink)
					ui.Text(c, "实时输入节奏").FontSize(10).TextColor(palette.muted)
				})
				ui.Spacer(c)
				status := "监听中"
				if popover.Paused != nil && popover.Paused() {
					status = "已暂停"
				} else if popover.Permission != nil && popover.Permission() {
					status = "需输入监控权限"
				}
				ui.Badge(c, status).FontSize(10)
			})
			ui.Row(c).Gap(8).Children(func() {
				popover.metricCard(c, "物理击键", fmt.Sprintf("%d", today.Keyboard), fmt.Sprintf("较昨日 %s", comparison(today.Keyboard, yesterday.Keyboard)))
				popover.metricCard(c, "键盘估算字数", fmt.Sprintf("%d", today.Estimated), "中文与英文估算")
			})
			ui.Row(c).Gap(8).Children(func() {
				popover.metricCard(c, "Voxt 语音", fmt.Sprintf("%d 字", today.Voice), fmt.Sprintf("%s · %d 字/分", voiceDuration(today.AudioMS), wordsPerMinute(today.Voice, today.AudioMS)))
				best := "暂无"
				if mostUsed != "" {
					best = fmt.Sprintf("%s · %d 次", mostUsed, mostUsedCount)
				}
				popover.metricCard(c, "快捷键", fmt.Sprintf("%d 次", today.Shortcuts), best)
			})
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "今日活跃").FontSize(11).Bold().TextColor(palette.secondary)
				popover.miniHours(c, today)
				ui.Text(c, fmt.Sprintf("连续活跃 %d 天", popover.Store.Streak(time.Now()))).FontSize(11).TextColor(palette.secondary)
			})
			if popover.Permission != nil && popover.Permission() {
				ui.Row(c).Padding(8).Gap(6).Background(ui.RGB(255, 248, 235)).Radius(7).Children(func() {
					ui.Text(c, "升级后仍显示已授权？请取消勾选、重新勾选并重启。").FontSize(10).Grow(1).TextColor(palette.secondary)
					if ui.Button(c, "打开设置并重检").Clicked() && popover.OpenPermissions != nil {
						popover.OpenPermissions()
					}
				})
			}
			if ui.PrimaryButton(c, "打开完整面板").FillWidth().Clicked() && popover.OpenDashboard != nil {
				popover.OpenDashboard()
			}
			ui.Row(c).Gap(6).Children(func() {
				if ui.Button(c, "暂停/恢复").Grow(1).Clicked() && popover.OnPause != nil {
					popover.OnPause()
				}
				if ui.Button(c, "同步 Voxt").Grow(1).Clicked() && popover.OnSync != nil {
					message, err := popover.OnSync()
					if err != nil {
						popover.SyncMessage = "同步失败"
					} else {
						popover.SyncMessage = message
					}
				}
				if ui.Button(c, "退出").Grow(1).Clicked() && popover.OnQuit != nil {
					popover.OnQuit()
				}
			})
			if popover.SyncMessage != "" {
				ui.Text(c, popover.SyncMessage).FontSize(10).TextColor(palette.muted)
			}
		})
	})
}

func (popover *PopoverView) metricCard(c *ui.Context, title, value, detail string) {
	ui.Column(c).Grow(1).Padding(8).Gap(3).Background(palette.canvas).Radius(8).Children(func() {
		ui.Text(c, title).FontSize(10).TextColor(palette.secondary)
		ui.Text(c, value).FontSize(17).Bold().TextColor(palette.ink)
		ui.Text(c, detail).FontSize(9).TextColor(palette.muted)
	})
}

func (popover *PopoverView) miniHours(c *ui.Context, day store.DayStats) {
	peak := 1
	for _, hour := range day.Hours {
		value := hour.Keyboard + hour.Voice + hour.Shortcuts
		if value > peak {
			peak = value
		}
	}
	ui.Row(c).Gap(2).Height(42).AlignItems(ui.End).Children(func() {
		for hour, stats := range day.Hours {
			value := stats.Keyboard + stats.Voice + stats.Shortcuts
			height := float32(value) / float32(peak) * 30
			if value > 0 && height < 2 {
				height = 2
			}
			ui.Box(c).Grow(1).Height(height).Background(palette.emerald).Radius(2).Tooltip(fmt.Sprintf("%02d 时 · %d", hour, value))
		}
	})
}
