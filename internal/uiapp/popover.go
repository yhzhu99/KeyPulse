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
	OnQuit          func()
	ShowTitle       func() bool
	SetShowTitle    func(bool)

	miniRect  ui.Rect
	hoverHour int
}

func (p *PopoverView) View(c *ui.Context) {
	c.SetTheme(keypulseTheme)
	now := time.Now().Local()
	key := now.Format("2006-01-02")
	today, yesterday := p.Store.DayComparison(key)
	shortcut, count := p.Store.MostUsedShortcut(key)
	streak := p.Store.Streak(now)
	kbStatus := resolveStatus(p.KeyboardStatus)
	showPerm := (p.Permission != nil && p.Permission()) || kbStatus == "待授权" || kbStatus == "需重授"

	ui.Column(c).Fill().Padding(14).Gap(9).Background(palette.surface).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, "KeyPulse").FontSize(17).FontWeight(600).LetterSpacing(-0.2).TextColor(palette.ink).SingleLine()
			ui.Spacer(c)
			popoverStatus(c, "键盘", kbStatus)
			popoverStatus(c, "Rime", resolveStatus(p.RimeStatus))
			popoverStatus(c, "Voxt", resolveStatus(p.VoxtStatus))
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
			} else if today.AudioMS > 0 {
				best = "今日语音 " + formatAudioDuration(today.AudioMS)
			}
			p.metricCard(c, "快捷键", formatNumber(today.Shortcuts)+" 次", best)
		})
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, "今日活跃").FontSize(11).FontWeight(600).TextColor(palette.ink).SingleLine()
				if p.hoverHour >= 1 && p.hoverHour <= 24 {
					h := p.hoverHour - 1
					st := today.Hours[h]
					detail := fmt.Sprintf("%02d:00 · 中%s 英%s · 键%s", h, formatNumber(st.ZhTotal()), formatNumber(st.EnWordsTotal()), formatNumber(st.Keystrokes))
					if st.AudioMS > 0 {
						detail += " · 语" + formatAudioDuration(st.AudioMS)
					}
					ui.Spacer(c)
					ui.Text(c, detail).FontSize(10).FontFeatures("tnum").TextColor(palette.accent).SingleLine().Ellipsis("…")
				} else {
					if today.AudioMS > 0 {
						ui.Text(c, "语音 "+formatAudioDuration(today.AudioMS)).FontSize(10).FontFeatures("tnum").TextColor(palette.muted).SingleLine()
					}
					ui.Spacer(c)
					ui.Text(c, fmt.Sprintf("连续活跃 %s 天", formatNumber(streak))).FontSize(10.5).FontFeatures("tnum").TextColor(palette.muted).SingleLine()
				}
			})
			p.miniHours(c, today)
		})
		if showPerm {
			warnMsg := "需要输入监控权限"
			if kbStatus == "需重授" {
				warnMsg = "更新后输入监控失效，请重勾并重启"
			}
			ui.Row(c).FillWidth().Padding(7, 9).Gap(6).AlignItems(ui.Center).Background(palette.warnBg).Border(1, palette.warnBorder).Radius(7).Children(func() {
				ui.Text(c, warnMsg).Grow(1).MinWidth(0).FontSize(10.5).TextColor(palette.warnText).SingleLine().Ellipsis("…")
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
	})
}

func popoverStatus(c *ui.Context, name, value string) {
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
	box := ui.Box(c).
		Key("popover-mini-hours").
		FillWidth().
		Height(36).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputPointerMove {
				return false
			}
			next := 0
			if p.miniRect.W > 0 && ev.X >= 0 && ev.X < p.miniRect.W && ev.Y >= 0 && ev.Y < p.miniRect.H {
				idx := int(ev.X / (p.miniRect.W / 24))
				if idx >= 0 && idx < 24 {
					next = idx + 1
				}
			}
			if next != p.hoverHour {
				p.hoverHour = next
				return true
			}
			return false
		}).
		Draw(func(painter *ui.Painter, r ui.Rect) {
			p.miniRect = r
			if r.W <= 0 || r.H <= 0 {
				return
			}
			const gap = float32(2)
			barW := (r.W - 23*gap) / 24
			if barW < 2 {
				barW = 2
			}
			for hour, h := range day.Hours {
				x := r.X + float32(hour)*(barW+gap)
				if p.hoverHour == hour+1 {
					painter.Fill(ui.Rect{X: x - 1, Y: r.Y, W: barW + 2, H: r.H}, ui.RGBA(37, 99, 235, 0.10), 2)
				}
				v := h.OutputTotal()
				if v == 0 {
					if h.Keystrokes > 0 || h.Shortcuts > 0 {
						painter.Fill(ui.Rect{X: x, Y: r.Y + r.H - 3, W: barW, H: 3}, ui.RGB(148, 163, 184), 1.5)
					} else {
						painter.Fill(ui.Rect{X: x, Y: r.Y + r.H - 2, W: barW, H: 2}, palette.track, 1)
					}
					continue
				}
				bh := float32(v) / float32(peak) * (r.H - 4)
				if bh < 3 {
					bh = 3
				}
				kv := h.RimeZh + h.KeyEnWords
				vv := h.VoiceTotal()
				switch {
				case kv > 0 && vv > 0:
					kh := max(2, bh*float32(kv)/float32(v))
					painter.Fill(ui.Rect{X: x, Y: r.Y + r.H - bh, W: barW, H: bh}, palette.voiceBar, 1.5)
					painter.Fill(ui.Rect{X: x, Y: r.Y + r.H - kh, W: barW, H: kh}, palette.accent, 1.5)
				case vv > 0:
					painter.Fill(ui.Rect{X: x, Y: r.Y + r.H - bh, W: barW, H: bh}, palette.voiceBar, 1.5)
				default:
					painter.Fill(ui.Rect{X: x, Y: r.Y + r.H - bh, W: barW, H: bh}, palette.accent, 1.5)
				}
			}
		})
	if !box.Hovered() {
		p.hoverHour = 0
	}
}
