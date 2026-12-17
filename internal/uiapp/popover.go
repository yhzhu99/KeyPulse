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
	c.SetTheme(keypulseTheme)
	now := time.Now().Local()
	key := now.Format("2006-01-02")
	today, yesterday := p.Store.DayComparison(key)
	shortcut, count := p.Store.MostUsedShortcut(key)
	streak := p.Store.Streak(now)
	ui.Column(c).Fill().Padding(14).Gap(9).Background(palette.surface).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, "KeyPulse").FontSize(17).FontWeight(600).LetterSpacing(-0.2).TextColor(palette.ink).SingleLine()
			ui.Spacer(c)
			popoverStatus(c, "键盘", p.KeyboardStatus)
			popoverStatus(c, "Rime", p.RimeStatus)
			popoverStatus(c, "Voxt", p.VoxtStatus)
		})
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			p.metricCard(c, "今日中文", formatNumber(today.ZhTotal())+" 字", fmt.Sprintf("Rime %s · 语音 %s", formatNumber(today.RimeZh), formatNumber(today.VoiceZh)))
			p.metricCard(c, "今日英文", formatNumber(today.EnWordsTotal())+" 词", fmt.Sprintf("键盘 %s · 语音 %s", formatNumber(today.KeyEnWords), formatNumber(today.VoiceEnWords)))
		})
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			p.metricCard(c, "物理击键", formatNumber(today.Keystrokes)+" 次", yesterdayComparison(today.Keystrokes, yesterday.Keystrokes))
			best := "暂无记录"
			if shortcut != "" {
				best = fmt.Sprintf("最常用 %s · %s", shortcut, formatNumber(count))
			}
			p.metricCard(c, "快捷键", formatNumber(today.Shortcuts)+" 次", best)
		})
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "今日活跃").FontSize(11).FontWeight(600).TextColor(palette.ink).SingleLine()
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf("连续活跃 %s 天", formatNumber(streak))).FontSize(10.5).FontFeatures("tnum").TextColor(palette.muted).SingleLine()
			})
			p.miniHours(c, today)
		})
		if p.Permission != nil && p.Permission() {
			ui.Row(c).FillWidth().Padding(7, 9).Gap(6).AlignItems(ui.Center).Background(palette.warnBg).Border(1, palette.warnBorder).Radius(7).Children(func() {
				ui.Text(c, "需要输入监控权限").Grow(1).MinWidth(0).FontSize(10.5).TextColor(palette.warnText).SingleLine()
				if ui.Button(c, "打开设置").Padding(3, 7).Clicked() && p.OpenPermissions != nil {
					p.OpenPermissions()
				}
				if ui.Button(c, "重启应用").Padding(3, 7).Clicked() && p.Restart != nil {
					p.Restart()
				}
			})
		}
		if ui.PrimaryButton(c, "打开完整面板").FillWidth().Clicked() && p.OpenDashboard != nil {
			p.OpenDashboard()
		}
		ui.Row(c).FillWidth().Gap(6).Children(func() {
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
			ui.Text(c, p.SyncMessage).FontSize(10).TextColor(palette.muted).SingleLine().Ellipsis("…")
		}
	})
}

func popoverStatus(c *ui.Context, name string, status func() string) {
	value := resolveStatus(status)
	ui.Row(c).AlignItems(ui.Center).Gap(3.5).Padding(2.5, 6).Radius(999).Background(palette.subtleBg).Border(1, palette.border).Shrink(0).Children(func() {
		ui.Box(c).Size(5, 5).Radius(2.5).Background(statusDotColor(value))
		ui.Text(c, name).FontSize(9.5).TextColor(palette.secondary).SingleLine()
	})
}

func (p *PopoverView) metricCard(c *ui.Context, title, value, detail string) {
	ui.Column(c).Grow(1).MinWidth(0).Padding(9, 10).Gap(3).Background(palette.subtleBg).Border(1, palette.border).Radius(8).Children(func() {
		ui.Text(c, title).FontSize(10.5).FontWeight(500).TextColor(palette.secondary).SingleLine()
		ui.Text(c, value).FontSize(16.5).FontWeight(600).FontFeatures("tnum").TextColor(palette.ink).SingleLine()
		ui.Text(c, detail).FontSize(9.5).FontFeatures("tnum").TextColor(palette.muted).SingleLine().Ellipsis("…")
	})
}

func (p *PopoverView) miniHours(c *ui.Context, day store.DayStats) {
	peak := 1
	for _, h := range day.Hours {
		if h.OutputTotal() > peak {
			peak = h.OutputTotal()
		}
	}
	ui.Box(c).FillWidth().Height(36).Draw(func(painter *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		const gap = float32(2)
		barW := (r.W - 23*gap) / 24
		if barW < 2 {
			barW = 2
		}
		ramp := heatRamps["写作产出"]
		for hour, h := range day.Hours {
			x := r.X + float32(hour)*(barW+gap)
			v := h.OutputTotal()
			if v == 0 {
				painter.Fill(ui.Rect{X: x, Y: r.Y + r.H - 2, W: barW, H: 2}, palette.track, 1)
				continue
			}
			bh := float32(v) / float32(peak) * (r.H - 4)
			if bh < 3 {
				bh = 3
			}
			painter.Fill(ui.Rect{X: x, Y: r.Y + r.H - bh, W: barW, H: bh}, ramp[scaledDayLevel(v, peak)], 1.5)
		}
	})
}
