package uiapp

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

type App struct {
	Store           *store.Store
	Metric          string
	Year            int
	Selected        string
	AppMode         bool
	Syncing         bool
	SyncMessage     string
	OpenPermissions func()
	OnSync          func() (string, error)
	Restart         func()
	KeyboardStatus  func() string
	RimeStatus      func() string
	VoxtStatus      func() string
	permissionState atomic.Bool
	pausedState     atomic.Bool
	timeMode        bool
}

func New(s *store.Store) *App {
	return &App{Store: s, Metric: "写作产出", Selected: time.Now().Format("2006-01-02")}
}
func (a *App) SetPermissionRequired(v bool) { a.permissionState.Store(v) }
func (a *App) PermissionRequired() bool     { return a.permissionState.Load() }
func (a *App) SetPaused(v bool)             { a.pausedState.Store(v) }
func (a *App) IsPaused() bool               { return a.pausedState.Load() }

func statusColor(value string) ui.Color {
	if value == "正常" || value == "已连接" || value == "已安装" {
		return palette.emerald
	}
	return ui.RGB(190, 125, 32)
}

func channelBadge(c *ui.Context, label string, status func() string) {
	value := "正常"
	if status != nil && status() != "" {
		value = status()
	}
	ui.Badge(c, label+" · "+value).TextColor(statusColor(value))
}

func (a *App) View(c *ui.Context) {
	snap := a.Store.Snapshot()
	todayKey := time.Now().Format("2006-01-02")
	today, yesterday := a.Store.DayComparison(todayKey)
	selected := snap.Days[a.Selected]
	ui.Scroll(c).Fill().Background(palette.canvas).Children(func() {
		ui.Column(c).Padding(18).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "KeyPulse").FontSize(23).Bold()
					ui.Text(c, "专注于节奏，不记录内容").FontSize(10).TextColor(palette.muted)
				})
				ui.Spacer(c)
				channelBadge(c, "键盘", a.KeyboardStatus)
				channelBadge(c, "Rime", a.RimeStatus)
				channelBadge(c, "Voxt", a.VoxtStatus)
				if ui.PrimaryButton(c, "同步 Voxt").Clicked() && a.OnSync != nil {
					a.SyncMessage, _ = a.OnSync()
				}
			})
			if a.permissionState.Load() {
				ui.Row(c).Padding(8).Gap(6).Background(ui.RGB(255, 248, 235)).Radius(7).Children(func() {
					ui.Text(c, "请在输入监控中允许 KeyPulse；若仍无响应，请移除后重新添加并重启。").Grow(1).FontSize(11)
					if ui.Button(c, "打开设置").Clicked() && a.OpenPermissions != nil {
						a.OpenPermissions()
					}
					if ui.Button(c, "重启应用").Clicked() && a.Restart != nil {
						a.Restart()
					}
				})
			}
			ui.Row(c).Gap(6).Children(func() {
				for _, metric := range []string{"写作产出", "中文字数", "英文词数", "物理击键", "快捷键"} {
					button := ui.Button(c, metric).Padding(6, 10).Radius(13)
					if metric == a.Metric {
						button = button.Background(palette.ink).TextColor(palette.surface)
					}
					if button.Clicked() {
						a.Metric = metric
					}
				}
			})
			ui.Row(c).Gap(8).Children(func() {
				card(c, "今日中文", fmt.Sprintf("%d 字", today.ZhTotal()), fmt.Sprintf("Rime %d · 语音 %d", today.RimeZh, today.VoiceZh))
				card(c, "今日英文", fmt.Sprintf("%d 词", today.EnWordsTotal()), fmt.Sprintf("键盘 %d · 语音 %d", today.KeyEnWords, today.VoiceEnWords))
				card(c, "今日击键", fmt.Sprintf("%d 次", today.Keystrokes), fmt.Sprintf("较昨日 %s", yesterdayComparison(today.Keystrokes, yesterday.Keystrokes)))
				card(c, "连续活跃", fmt.Sprintf("%d 天", a.Store.Streak(time.Now())), fmt.Sprintf("Voxt %d 字词", today.VoiceTotal()))
			})
			heatmap(c, snap, a.Metric, &a.Year, &a.Selected)
			ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Padding(12).Background(palette.surface).Border(1, palette.border).Radius(9).Children(func() {
					ui.Row(c).Gap(4).Children(func() {
						ui.Text(c, "分时段分布").Bold()
						ui.Spacer(c)
						b := ui.Button(c, "24 小时")
						if !a.timeMode {
							b = b.Background(palette.ink).TextColor(palette.surface)
						}
						if b.Clicked() {
							a.timeMode = false
						}
						b = ui.Button(c, "7 × 24")
						if a.timeMode {
							b = b.Background(palette.ink).TextColor(palette.surface)
						}
						if b.Clicked() {
							a.timeMode = true
						}
					})
					if a.timeMode {
						matrix(c, snap, a.Metric)
					} else {
						hourChart(c, selected, a.Metric, a.Selected)
					}
				})
				ui.Column(c).Grow(1).Padding(12).Background(palette.surface).Border(1, palette.border).Radius(9).Children(func() {
					ui.Row(c).Gap(4).Children(func() {
						ui.Text(c, "分布").Bold()
						ui.Spacer(c)
						b := ui.Button(c, "快捷键")
						if !a.AppMode {
							b = b.Background(palette.ink).TextColor(palette.surface)
						}
						if b.Clicked() {
							a.AppMode = false
						}
						b = ui.Button(c, "常用应用")
						if a.AppMode {
							b = b.Background(palette.ink).TextColor(palette.surface)
						}
						if b.Clicked() {
							a.AppMode = true
						}
					})
					shortcutPanel(c, snap, a.AppMode)
				})
			})
			if a.SyncMessage != "" {
				ui.Text(c, a.SyncMessage).FontSize(10).TextColor(palette.muted)
			}
		})
	})
}
func percent(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a-b) / float64(b) * 100
}

func yesterdayComparison(today, yesterday int) string {
	if yesterday == 0 {
		if today == 0 {
			return "持平"
		}
		return "新增"
	}
	return fmt.Sprintf("%+.0f%%", percent(today, yesterday))
}
