package uiapp

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

type PopoverView struct {
	Store           *store.Store
	Permission      func() bool
	KeyboardStatus  func() string
	RimeStatus      func() string
	VoxtStatus      func() string
	OpenPermissions func()
	Restart         func()
	OpenDashboard   func()
	Paused          func() bool
	OnPause         func()
	OnSync          func() (string, error)
	OnQuit          func()
	ShowTitle       func() bool
	SetShowTitle    func(bool)
	SyncMessage     string
}

func (p *PopoverView) View(c *ui.Context) {
	key := time.Now().Format("2006-01-02")
	today, yesterday := p.Store.DayComparison(key)
	shortcut, count := p.Store.MostUsedShortcut(key)
	ui.Column(c).Padding(14).Gap(8).Background(palette.surface).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, "KeyPulse").FontSize(18).Bold()
			ui.Spacer(c)
			popoverStatus(c, "键盘", p.KeyboardStatus)
			popoverStatus(c, "Rime", p.RimeStatus)
			popoverStatus(c, "Voxt", p.VoxtStatus)
		})
		ui.Row(c).Gap(7).Children(func() {
			p.metricCard(c, "今日中文", fmt.Sprintf("%d 字", today.ZhTotal()), fmt.Sprintf("Rime %d · 语音 %d", today.RimeZh, today.VoiceZh))
			p.metricCard(c, "今日英文", fmt.Sprintf("%d 词", today.EnWordsTotal()), fmt.Sprintf("键盘 %d · 语音 %d", today.KeyEnWords, today.VoiceEnWords))
		})
		ui.Row(c).Gap(7).Children(func() {
			p.metricCard(c, "物理击键", fmt.Sprintf("%d 次", today.Keystrokes), fmt.Sprintf("较昨日 %s", yesterdayComparison(today.Keystrokes, yesterday.Keystrokes)))
			best := "暂无"
			if shortcut != "" {
				best = fmt.Sprintf("最常用 %s · %d", shortcut, count)
			}
			p.metricCard(c, "快捷键", fmt.Sprintf("%d 次", today.Shortcuts), best)
		})
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, "今日活跃").FontSize(11).Bold()
			p.miniHours(c, today)
			ui.Text(c, fmt.Sprintf("连续活跃 %d 天", p.Store.Streak(time.Now()))).FontSize(10).TextColor(palette.secondary)
		})
		if p.Permission != nil && p.Permission() {
			ui.Row(c).Padding(7).Gap(5).Background(ui.RGB(255, 248, 235)).Radius(7).Children(func() {
				ui.Text(c, "需要输入监控权限").Grow(1).FontSize(10)
				if ui.Button(c, "打开设置").Clicked() && p.OpenPermissions != nil {
					p.OpenPermissions()
				}
				if ui.Button(c, "重启应用").Clicked() && p.Restart != nil {
					p.Restart()
				}
			})
		}
		if ui.PrimaryButton(c, "打开完整面板").FillWidth().Clicked() && p.OpenDashboard != nil {
			p.OpenDashboard()
		}
		ui.Row(c).Gap(5).Children(func() {
			pauseLabel := "暂停"
			if p.Paused != nil && p.Paused() {
				pauseLabel = "恢复"
			}
			if ui.Button(c, pauseLabel).Grow(1).Clicked() && p.OnPause != nil {
				p.OnPause()
			}
			if ui.Button(c, "同步").Grow(1).Clicked() && p.OnSync != nil {
				p.SyncMessage, _ = p.OnSync()
			}
			show := true
			if p.ShowTitle != nil {
				show = p.ShowTitle()
			}
			label := "顶栏开"
			if !show {
				label = "顶栏关"
			}
			if ui.Button(c, label).Grow(1).Clicked() && p.SetShowTitle != nil {
				p.SetShowTitle(!show)
			}
			if ui.Button(c, "退出").Grow(1).Clicked() && p.OnQuit != nil {
				p.OnQuit()
			}
		})
		if p.SyncMessage != "" {
			ui.Text(c, p.SyncMessage).FontSize(9).TextColor(palette.muted)
		}
	})
}
func popoverStatus(c *ui.Context, name string, status func() string) {
	value := "正常"
	if status != nil && status() != "" {
		value = status()
	}
	ui.Badge(c, name+" · "+value).FontSize(9).TextColor(statusColor(value))
}

func (p *PopoverView) metricCard(c *ui.Context, title, value, detail string) {
	ui.Column(c).Grow(1).Padding(8).Gap(3).Background(palette.canvas).Radius(8).Children(func() {
		ui.Text(c, title).FontSize(10).TextColor(palette.secondary)
		ui.Text(c, value).FontSize(17).Bold()
		ui.Text(c, detail).FontSize(9).TextColor(palette.muted)
	})
}
func (p *PopoverView) miniHours(c *ui.Context, day store.DayStats) {
	peak := 1
	for _, h := range day.Hours {
		if h.OutputTotal() > peak {
			peak = h.OutputTotal()
		}
	}
	ui.Row(c).Gap(2).Height(34).AlignItems(ui.End).Children(func() {
		for hour, h := range day.Hours {
			v := h.OutputTotal()
			if v == 0 {
				ui.Box(c).Grow(1).Height(2).Background(ui.RGB(229, 231, 235)).Radius(1).Tooltip(fmt.Sprintf("%02d 时 · %d 字词", hour, v))
				continue
			}
			height := float32(v) / float32(peak) * 25
			if height < 2 {
				height = 2
			}
			ui.Box(c).Grow(1).Height(height).Background(palette.emerald).Radius(2).Tooltip(fmt.Sprintf("%02d 时 · %d 字词", hour, v))
		}
	})
}
