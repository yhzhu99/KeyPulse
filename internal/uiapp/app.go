package uiapp

import (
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

	cache           dashboardCache
	heatRect        ui.Rect
	heatLayout      heatmapLayout
	heatHoverIdx    int
	hourRect        ui.Rect
	hourHoverIdx    int
	matrixRect      ui.Rect
	matrixHoverW    int
	matrixHoverH    int
	appsScroll      ui.ScrollState
	shortcutsScroll ui.ScrollState
}

func New(s *store.Store) *App {
	return &App{
		Store:        s,
		Metric:       "写作产出",
		Selected:     time.Now().Format("2006-01-02"),
		AppMode:      true,
		heatHoverIdx: -1,
		hourHoverIdx: -1,
		matrixHoverW: -1,
		matrixHoverH: -1,
	}
}

func (a *App) SetPermissionRequired(v bool) { a.permissionState.Store(v) }
func (a *App) PermissionRequired() bool     { return a.permissionState.Load() }
func (a *App) SetPaused(v bool)             { a.pausedState.Store(v) }
func (a *App) IsPaused() bool               { return a.pausedState.Load() }

func resolveStatus(fn func() string) string {
	if fn != nil {
		if value := fn(); value != "" {
			return value
		}
	}
	return "正常"
}

func statusStripItem(c *ui.Context, label, value string) {
	ui.Row(c).AlignItems(ui.Center).Gap(5).Shrink(0).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(statusDotColor(value))
		ui.Text(c, label+" · "+value).FontSize(11).TextColor(palette.secondary).SingleLine()
	})
}

func (a *App) metricIndex() int {
	for i, m := range metricLabels {
		if m == a.Metric {
			return i
		}
	}
	return 0
}

func (a *App) View(c *ui.Context) {
	c.SetTheme(keypulseTheme)
	now := time.Now().Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayKey := today.Format("2006-01-02")
	if a.Selected == "" {
		a.Selected = todayKey
	}
	a.cache.ensureSnapshot(a.Store, now)

	winW, winH := c.Size()
	if winW <= 0 {
		winW = 980
	}
	if winH <= 0 {
		winH = 720
	}

	const outerPadX = float32(22)
	outerPadY := float32(16)
	if winH <= 640 {
		outerPadY = 12
	}
	const cardPadX = float32(16)
	availHeatInnerW := winW - outerPadX*2 - cardPadX*2
	if availHeatInnerW < 640 {
		availHeatInnerW = 640
	}

	hasPermBanner := a.permissionState.Load()

	// Estimate top height so the equal-height bottom pair fills the viewport cleanly
	// without causing an outer scrollbar at default or minimum sizes, while scrolling smoothly if shrunk further.
	heatLayoutEst := computeHeatmapLayout(availHeatInnerW, 53)
	topEst := outerPadY*2 + 40 + 14 + 84 + 16 + 32 + 10 + (28 + 24 + 20 + heatLayoutEst.totalH + 18) + 12
	if hasPermBanner {
		topEst += 46
	}
	bottomH := winH - topEst
	if bottomH < 194 {
		bottomH = 194
	}
	if bottomH > 380 {
		bottomH = 380
	}

	ui.Scroll(c).Key("dashboard-root-scroll").Fill().Background(palette.canvas).Children(func() {
		ui.Column(c).FillWidth().Padding(outerPadY, outerPadX, outerPadY, outerPadX).Gap(14).Children(func() {
			// 1. Header bar
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "KeyPulse").
						FontSize(21).
						FontWeight(600).
						LetterSpacing(-0.3).
						TextColor(palette.ink).
						SingleLine()
					ui.Text(c, "专注于节奏，不记录内容").
						FontSize(11).
						TextColor(palette.muted).
						SingleLine()
				})
				ui.Spacer(c)
				if a.SyncMessage != "" {
					ui.Text(c, a.SyncMessage).
						FontSize(11).
						TextColor(palette.muted).
						SingleLine().
						Ellipsis("…")
				}
				ui.Row(c).
					AlignItems(ui.Center).
					Padding(5, 10).
					Gap(9).
					Background(palette.surface).
					Border(1, palette.border).
					Radius(8).
					Shrink(0).
					Children(func() {
						statusStripItem(c, "键盘", resolveStatus(a.KeyboardStatus))
						ui.Box(c).Width(1).Height(11).Background(palette.border)
						statusStripItem(c, "Rime", resolveStatus(a.RimeStatus))
						ui.Box(c).Width(1).Height(11).Background(palette.border)
						statusStripItem(c, "Voxt", resolveStatus(a.VoxtStatus))
					})
				if actionButton(c, "sync-voxt", "同步 Voxt") && a.OnSync != nil {
					a.SyncMessage, _ = a.OnSync()
				}
			})

			if hasPermBanner {
				ui.Row(c).
					FillWidth().
					Padding(9, 12).
					Gap(8).
					AlignItems(ui.Center).
					Background(palette.warnBg).
					Border(1, palette.warnBorder).
					Radius(9).
					Children(func() {
						ui.Text(c, "请在「输入监控」中允许 KeyPulse；若仍无响应，请移除后重新添加并重启。").
							Grow(1).
							MinWidth(0).
							FontSize(11.5).
							TextColor(palette.warnText).
							SingleLine().
							Ellipsis("…")
						if actionButton(c, "perm-open", "打开设置") && a.OpenPermissions != nil {
							a.OpenPermissions()
						}
						if actionButton(c, "perm-restart", "重启应用") && a.Restart != nil {
							a.Restart()
						}
					})
			}

			// 2. Fixed Today Overview KPI Cards
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
				kpiCard(c, "今日中文", a.cache.kpiZhVal, "字", a.cache.kpiZhDetail)
				kpiCard(c, "今日英文", a.cache.kpiEnVal, "词", a.cache.kpiEnDetail)
				kpiCard(c, "今日击键", a.cache.kpiKeyVal, "次", a.cache.kpiKeyDetail)
				kpiCard(c, "连续活跃", a.cache.kpiStreakVal, "天", a.cache.kpiStreakDetail)
			})

			// 3. Unified Analytics Section (Metric control tightly coupled to Heatmap & Charts below)
			ui.Column(c).FillWidth().Gap(10).Padding(2, 0, 0, 0).Children(func() {
				// Metric dimension bar
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					currentMetricIdx := a.metricIndex()
					nextMetricIdx := segmentedControl(c, "metric", metricLabels, currentMetricIdx, false)
					if nextMetricIdx != currentMetricIdx && nextMetricIdx >= 0 && nextMetricIdx < len(metricLabels) {
						a.Metric = metricLabels[nextMetricIdx]
						a.heatHoverIdx = -1
						a.hourHoverIdx = -1
						a.matrixHoverW, a.matrixHoverH = -1, -1
					}
					ui.Spacer(c)
					if a.Selected != todayKey {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
							ui.Text(c, "已选 "+a.Selected).
								FontSize(11.5).
								FontFeatures("tnum").
								TextColor(palette.secondary).
								SingleLine()
							if subtlePillButton(c, "back-today", "回到今天") {
								a.Selected = todayKey
								a.Year = 0
							}
						})
					} else {
						ui.Text(c, "今日 · "+a.cache.todayFormatted).
							FontSize(11.5).
							FontFeatures("tnum").
							TextColor(palette.muted).
							SingleLine()
					}
				})

				// Heatmap card
				a.renderHeatmapCard(c, today, availHeatInnerW)

				// Bottom equal-height two-column analytics cards
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
					// Left card: Hourly / 7x24 distribution
					ui.Column(c).
						Grow(1).
						MinWidth(0).
						Height(bottomH).
						Padding(14, 16).
						Gap(10).
						Background(palette.surface).
						Border(1, palette.border).
						Radius(10).
						Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, "分时段分布").
									FontSize(13).
									FontWeight(600).
									TextColor(palette.ink).
									SingleLine()
								contextLabel := a.Selected
								if a.timeMode {
									contextLabel = "全周期作息"
								}
								ui.Text(c, contextLabel).
									FontSize(11).
									FontFeatures("tnum").
									TextColor(palette.muted).
									SingleLine()
								ui.Spacer(c)
								timeIdx := 0
								if a.timeMode {
									timeIdx = 1
								}
								nextTimeIdx := segmentedControl(c, "time-mode", timeModeLabels, timeIdx, true)
								if nextTimeIdx != timeIdx {
									a.timeMode = nextTimeIdx == 1
									a.hourHoverIdx = -1
									a.matrixHoverW, a.matrixHoverH = -1, -1
								}
							})
							if a.timeMode {
								a.renderMatrixChart(c)
							} else {
								a.renderHourChart(c)
							}
						})

					// Right card: Apps / Shortcuts scrollable list
					ui.Column(c).
						Grow(1).
						MinWidth(0).
						Height(bottomH).
						Padding(14, 16).
						Gap(10).
						Background(palette.surface).
						Border(1, palette.border).
						Radius(10).
						Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
								cardTitle := "常用应用"
								countLabel := a.cache.appsCountLabel
								if !a.AppMode {
									cardTitle = "高频快捷键"
									countLabel = a.cache.scCountLabel
								}
								ui.Text(c, cardTitle).
									FontSize(13).
									FontWeight(600).
									TextColor(palette.ink).
									SingleLine()
								ui.Text(c, countLabel).
									FontSize(11).
									FontFeatures("tnum").
									TextColor(palette.muted).
									SingleLine()
								ui.Spacer(c)
								distIdx := 0
								if !a.AppMode {
									distIdx = 1
								}
								nextDistIdx := segmentedControl(c, "dist-mode", distModeLabels, distIdx, true)
								if nextDistIdx != distIdx {
									a.AppMode = nextDistIdx == 0
								}
							})
							a.renderDistributionList(c)
						})
				})
			})
		})
	})
}
