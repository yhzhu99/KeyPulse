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
	Permission      bool
	Paused          bool
	Metric          string
	Year            int
	Selected        string
	AppMode         bool
	Syncing         bool
	SyncMessage     string
	OpenPermissions func()
	OnSync          func() (string, error)
	permissionState atomic.Bool
	pausedState     atomic.Bool
	timeMode        bool
}

func (app *App) SetPermissionRequired(required bool) {
	app.permissionState.Store(required)
}

func (app *App) PermissionRequired() bool {
	return app.permissionState.Load()
}

func (app *App) SetPaused(paused bool) {
	app.pausedState.Store(paused)
}

func (app *App) IsPaused() bool {
	return app.pausedState.Load()
}

func New(statistics *store.Store) *App {
	return &App{
		Store:    statistics,
		Metric:   "综合输入",
		Selected: time.Now().Format("2006-01-02"),
	}
}

func (app *App) View(c *ui.Context) {
	if app.Metric == "" {
		app.Metric = "综合输入"
	}
	snapshot := app.Store.Snapshot()
	todayKey := time.Now().Format("2006-01-02")
	today, yesterday := app.Store.DayComparison(todayKey)
	selected := snapshot.Days[app.Selected]
	mostUsed, mostUsedCount := app.Store.MostUsedShortcut(todayKey)

	ui.Scroll(c).Fill().Background(palette.canvas).Children(func() {
		ui.Column(c).Padding(18).Gap(14).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "KeyPulse").FontSize(24).Bold().TextColor(palette.ink)
					ui.Text(c, "专注于节奏，不记录内容").FontSize(11).TextColor(palette.muted)
				})
				ui.Spacer(c)
				status := "监听中"
				if app.Paused || app.pausedState.Load() {
					status = "已暂停"
				} else if app.Permission || app.permissionState.Load() {
					status = "需输入监控权限"
				}
				ui.Badge(c, status).TextColor(palette.secondary)
				if ui.PrimaryButton(c, "同步 Voxt").Clicked() {
					app.Syncing = true
					app.SyncMessage = "正在同步历史记录"
					if app.OnSync != nil {
						message, err := app.OnSync()
						if err != nil {
							app.SyncMessage = message
						} else {
							app.SyncMessage = message
						}
					}
					app.Syncing = false
				}
			})

			if app.Permission || app.permissionState.Load() {
				ui.Row(c).Padding(10).Gap(8).Background(ui.RGB(255, 248, 235)).Radius(7).Children(func() {
					ui.Text(c, "键盘统计需要输入监控权限；Voxt 历史数据仍可正常查看。若升级后仍已勾选，请取消勾选、重新勾选并重启 KeyPulse。").FontSize(12).Grow(1).TextColor(palette.secondary)
					if ui.Button(c, "打开设置并重新检测").Clicked() {
						if app.OpenPermissions != nil {
							app.OpenPermissions()
						}
						app.SyncMessage = "正在重新检测输入监控权限"
					}
				})
			}

			ui.Row(c).Gap(8).Children(func() {
				for _, metric := range []string{"综合输入", "键盘击键", "Voxt 语音", "快捷键"} {
					button := ui.Button(c, metric).Padding(7, 12).Radius(15)
					if metric == app.Metric {
						button = button.Background(palette.ink).TextColor(palette.surface)
					}
					if button.Clicked() {
						app.Metric = metric
					}
				}
			})

			ui.Row(c).Gap(10).Children(func() {
				card(c, "今日键盘", fmt.Sprintf("%d 次", today.Keyboard), fmt.Sprintf("估算字数 %d · 较昨日 %s", today.Estimated, comparison(today.Keyboard, yesterday.Keyboard)))
				card(c, "今日 Voxt 语音", fmt.Sprintf("%d 字", today.Voice), fmt.Sprintf("时长 %s · 语速 %d 字/分", voiceDuration(today.AudioMS), wordsPerMinute(today.Voice, today.AudioMS)))
				best := "暂无"
				if mostUsed != "" {
					best = fmt.Sprintf("%s（%d 次）", mostUsed, mostUsedCount)
				}
				card(c, "今日快捷键", fmt.Sprintf("%d 次", today.Shortcuts), "最常用 "+best)
				card(c, "连续活跃", fmt.Sprintf("%d 天", app.Store.Streak(time.Now())), fmt.Sprintf("累计记录 %d 天", len(snapshot.Days)))
			})

			heatmap(c, snapshot, app.Metric, &app.Year, &app.Selected)

			ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Padding(14).Gap(12).Background(palette.surface).Border(1, palette.border).Radius(10).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "分时段分布").FontSize(14).Bold()
						ui.Spacer(c)
						hourlyBtn := ui.Button(c, "24 小时柱图").Padding(4, 10).Radius(12)
						if !app.timeMode {
							hourlyBtn = hourlyBtn.Background(palette.ink).TextColor(palette.surface)
						}
						if hourlyBtn.Clicked() {
							app.timeMode = false
						}
						matrixBtn := ui.Button(c, "7 × 24 矩阵").Padding(4, 10).Radius(12)
						if app.timeMode {
							matrixBtn = matrixBtn.Background(palette.ink).TextColor(palette.surface)
						}
						if matrixBtn.Clicked() {
							app.timeMode = true
						}
					})
					if app.timeMode {
						matrix(c, snapshot, app.Metric)
					} else {
						hourChart(c, selected, app.Metric, app.Selected)
					}
				})
				ui.Column(c).Grow(1).Padding(14).Gap(12).Background(palette.surface).Border(1, palette.border).Radius(10).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "快捷键与应用分布").FontSize(14).Bold()
						ui.Spacer(c)
						scBtn := ui.Button(c, "快捷键").Padding(4, 10).Radius(12)
						if !app.AppMode {
							scBtn = scBtn.Background(palette.ink).TextColor(palette.surface)
						}
						if scBtn.Clicked() {
							app.AppMode = false
						}
						appBtn := ui.Button(c, "常用应用").Padding(4, 10).Radius(12)
						if app.AppMode {
							appBtn = appBtn.Background(palette.ink).TextColor(palette.surface)
						}
						if appBtn.Clicked() {
							app.AppMode = true
						}
					})
					shortcutPanel(c, snapshot, app.AppMode)
				})
			})
			if app.SyncMessage != "" {
				ui.Text(c, app.SyncMessage).FontSize(11).TextColor(palette.muted)
			}
		})
	})
}

func comparison(today, yesterday int) string {
	if yesterday == 0 {
		if today == 0 {
			return "持平"
		}
		return "新增"
	}
	change := float64(today-yesterday) / float64(yesterday) * 100
	return fmt.Sprintf("%+.0f%%", change)
}

func voiceDuration(milliseconds int64) string {
	return fmt.Sprintf("%d 分 %d 秒", milliseconds/60000, (milliseconds/1000)%60)
}

func wordsPerMinute(characters int, milliseconds int64) int {
	if milliseconds <= 0 {
		return 0
	}
	return int(float64(characters) / float64(milliseconds) * 60000)
}
