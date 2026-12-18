package uiapp

import (
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

type App struct {
	Store           *store.Store
	Scope           TimeScope
	Metric          string
	Year            int
	Selected        string
	SelectedApp     string
	AppMode         bool
	OpenPermissions func()
	Restart         func()
	KeyboardStatus  func() string
	RimeStatus      func() string
	VoxtStatus      func() string
	permissionState atomic.Bool
	pausedState     atomic.Bool
	followToday     bool
	lastTodayKey    string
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
	appTrendRect    ui.Rect
	appTrendHover   int
	appsScroll      ui.ScrollState
	shortcutsScroll ui.ScrollState
}

func New(s *store.Store) *App {
	todayKey := time.Now().Local().Format("2006-01-02")
	return &App{
		Store:         s,
		Scope:         ScopeDay,
		Metric:        "写作产出",
		Selected:      todayKey,
		AppMode:       true,
		followToday:   true,
		lastTodayKey:  todayKey,
		heatHoverIdx:  -1,
		hourHoverIdx:  -1,
		matrixHoverW:  -1,
		matrixHoverH:  -1,
		appTrendHover: -1,
	}
}

func (a *App) SetPermissionRequired(v bool) { a.permissionState.Store(v) }
func (a *App) PermissionRequired() bool     { return a.permissionState.Load() }
func (a *App) SetPaused(v bool)             { a.pausedState.Store(v) }
func (a *App) IsPaused() bool               { return a.pausedState.Load() }

func (a *App) clearHovers() {
	a.heatHoverIdx = -1
	a.hourHoverIdx = -1
	a.matrixHoverW, a.matrixHoverH = -1, -1
	a.appTrendHover = -1
}

func (a *App) syncTodayRollover(todayKey string) {
	if a.Selected == "" {
		a.Selected = todayKey
		a.followToday = true
	} else if a.lastTodayKey != "" && a.lastTodayKey != todayKey {
		if a.followToday && a.Selected == a.lastTodayKey {
			a.Selected = todayKey
			a.clearHovers()
		}
	}
	a.lastTodayKey = todayKey
}

func (a *App) selectDate(date, todayKey string) {
	a.Selected = date
	a.Scope = ScopeDay
	a.followToday = (date == todayKey)
	a.clearHovers()
}

func (a *App) resetToCurrentPeriod(today time.Time) {
	todayKey := today.Format("2006-01-02")
	a.Selected = todayKey
	a.followToday = true
	if a.Scope == ScopeYear && containsYear(a.cache.years, today.Year()) {
		a.Year = today.Year()
	} else {
		a.Year = 0
	}
	a.clearHovers()
}

func (a *App) stepPeriod(delta int, today time.Time) {
	todayKey := today.Format("2006-01-02")
	sel := parseDateOr(a.Selected, today)
	switch a.Scope {
	case ScopeDay:
		next := sel.AddDate(0, 0, delta)
		if next.After(today) {
			next = today
		}
		a.Selected = next.Format("2006-01-02")
		a.followToday = (a.Selected == todayKey)
		if next.Before(today.AddDate(0, 0, -364)) && containsYear(a.cache.years, next.Year()) {
			a.Year = next.Year()
		} else if a.Year > 0 && next.Year() != a.Year {
			if containsYear(a.cache.years, next.Year()) {
				a.Year = next.Year()
			} else {
				a.Year = 0
			}
		}
	case ScopeMonth:
		next := time.Date(sel.Year(), sel.Month()+time.Month(delta), 1, 0, 0, 0, 0, time.Local)
		if next.Year() > today.Year() || (next.Year() == today.Year() && next.Month() > today.Month()) {
			a.Selected = todayKey
			a.followToday = true
			a.Year = 0
		} else if next.Year() == today.Year() && next.Month() == today.Month() {
			a.Selected = todayKey
			a.followToday = true
		} else {
			a.Selected = next.Format("2006-01-02")
			a.followToday = false
			if next.Before(today.AddDate(0, 0, -364)) && containsYear(a.cache.years, next.Year()) {
				a.Year = next.Year()
			} else if a.Year > 0 && next.Year() != a.Year {
				if containsYear(a.cache.years, next.Year()) {
					a.Year = next.Year()
				} else {
					a.Year = 0
				}
			}
		}
	case ScopeYear:
		targetYear := sel.Year() + delta
		if targetYear >= today.Year() {
			a.Selected = todayKey
			a.followToday = true
			if containsYear(a.cache.years, today.Year()) {
				a.Year = today.Year()
			} else {
				a.Year = 0
			}
		} else if targetYear >= 1970 {
			a.Selected = latestActiveDayInYear(a.cache.snapshot, targetYear, a.Metric, today)
			a.followToday = false
			if containsYear(a.cache.years, targetYear) {
				a.Year = targetYear
			} else {
				a.Year = 0
			}
		}
	}
	a.clearHovers()
}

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
	a.syncTodayRollover(todayKey)
	a.cache.ensureSnapshot(a.Store, now)
	ps := a.cache.ensurePeriod(a.Scope, a.Selected, a.SelectedApp, today)

	winW, winH := c.Size()
	if winW <= 0 {
		winW = 980
	}
	if winH <= 0 {
		winH = 720
	}

	const outerPadX = float32(22)
	outerPadY := float32(14)
	sectionGap := float32(11)
	if winH <= 650 {
		outerPadY = 10
		sectionGap = 9
	}
	const cardPadX = float32(16)
	availHeatInnerW := winW - outerPadX*2 - cardPadX*2
	if availHeatInnerW < 640 {
		availHeatInnerW = 640
	}

	kbStatus := resolveStatus(a.KeyboardStatus)
	hasPermBanner := a.permissionState.Load() || kbStatus == "待授权" || kbStatus == "需重授"

	heatLayoutEst := computeHeatmapLayout(availHeatInnerW, 53)
	topEst := outerPadY*2 + 34 + sectionGap + 28 + sectionGap + 80 + sectionGap + 28 + 8 + (28 + 22 + 18 + heatLayoutEst.totalH + 16) + 10
	if hasPermBanner {
		topEst += 44 + sectionGap
	}
	bottomH := winH - topEst
	if bottomH < 184 {
		bottomH = 184
	}
	if bottomH > 380 {
		bottomH = 380
	}

	ui.Scroll(c).Key("dashboard-root-scroll").Fill().Background(palette.canvas).Children(func() {
		ui.Column(c).FillWidth().Padding(outerPadY, outerPadX, outerPadY, outerPadX).Gap(sectionGap).Children(func() {
			// 1. Header bar with calm Streak badge & live source status
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, "KeyPulse").
						FontSize(20).
						FontWeight(600).
						LetterSpacing(-0.3).
						TextColor(palette.ink).
						SingleLine()
					ui.Box(c).
						Padding(3, 8).
						Radius(999).
						Background(palette.surface).
						Border(1, palette.border).
						Shrink(0).
						Children(func() {
							ui.Text(c, a.cache.streakLabel).
								FontSize(10.5).
								FontWeight(500).
								FontFeatures("tnum").
								TextColor(palette.secondary).
								SingleLine()
						})
					ui.Text(c, "专注于节奏，不记录内容").
						FontSize(11).
						TextColor(palette.muted).
						SingleLine()
				})
				ui.Spacer(c)
				ui.Row(c).
					AlignItems(ui.Center).
					Padding(5, 11).
					Gap(9).
					Background(palette.surface).
					Border(1, palette.border).
					Radius(8).
					Shrink(0).
					Children(func() {
						statusStripItem(c, "键盘", kbStatus)
						ui.Box(c).Width(1).Height(11).Background(palette.border)
						statusStripItem(c, "Rime", resolveStatus(a.RimeStatus))
						ui.Box(c).Width(1).Height(11).Background(palette.border)
						statusStripItem(c, "Voxt", resolveStatus(a.VoxtStatus))
					})
			})

			if hasPermBanner {
				bannerText := "请在「系统设置 → 输入监控」中允许 KeyPulse；若更新后仍无击键，请移除后重新添加并重启。"
				if kbStatus == "需重授" {
					bannerText = "检测到更新后输入监控已失效（仅收到 Rime 提交）：请在「输入监控」中移除（−）再重新添加 KeyPulse 并重启。"
				}
				ui.Row(c).
					FillWidth().
					Padding(8, 12).
					Gap(8).
					AlignItems(ui.Center).
					Background(palette.warnBg).
					Border(1, palette.warnBorder).
					Radius(9).
					Children(func() {
						ui.Text(c, bannerText).
							Grow(1).
							MinWidth(0).
							FontSize(11.5).
							TextColor(palette.warnText).
							SingleLine().
							Ellipsis("…")
						if actionButton(c, "perm-open", "打开输入监控") && a.OpenPermissions != nil {
							a.OpenPermissions()
						}
						if actionButton(c, "perm-restart", "重启应用") && a.Restart != nil {
							a.Restart()
						}
					})
			}

			// 2. Unified Time Scope & Period Context Bar
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				curScopeIdx := int(a.Scope)
				nextScopeIdx := segmentedControl(c, "scope", scopeLabels, curScopeIdx, true)
				if nextScopeIdx != curScopeIdx && nextScopeIdx >= 0 && nextScopeIdx < len(scopeLabels) {
					a.Scope = TimeScope(nextScopeIdx)
					sel := parseDateOr(a.Selected, today)
					if a.Scope == ScopeYear && containsYear(a.cache.years, sel.Year()) {
						a.Year = sel.Year()
					}
					a.clearHovers()
					ps = a.cache.ensurePeriod(a.Scope, a.Selected, a.SelectedApp, today)
				}

				if a.Scope != ScopeAll {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
						if stepperButton(c, "period-prev", "‹", false) {
							a.stepPeriod(-1, today)
							ps = a.cache.ensurePeriod(a.Scope, a.Selected, a.SelectedApp, today)
						}
						ui.Text(c, ps.periodLabel).
							FontSize(12).
							FontWeight(500).
							FontFeatures("tnum").
							TextColor(palette.ink).
							SingleLine()
						if stepperButton(c, "period-next", "›", !ps.canStepNext) {
							a.stepPeriod(1, today)
							ps = a.cache.ensurePeriod(a.Scope, a.Selected, a.SelectedApp, today)
						}
					})
					if ps.showReset && subtlePillButton(c, "period-reset", ps.resetLabel) {
						a.resetToCurrentPeriod(today)
						ps = a.cache.ensurePeriod(a.Scope, a.Selected, a.SelectedApp, today)
					}
				} else {
					ui.Text(c, ps.periodLabel).
						FontSize(12).
						FontWeight(500).
						FontFeatures("tnum").
						TextColor(palette.secondary).
						SingleLine()
				}

				ui.Spacer(c)
				if a.SelectedApp != "" {
					if filterChipButton(c, "clear-app-filter", "应用 · "+a.SelectedApp) {
						a.SelectedApp = ""
						a.clearHovers()
						ps = a.cache.ensurePeriod(a.Scope, a.Selected, a.SelectedApp, today)
					}
				} else {
					ui.Text(c, "点击下方应用可按日钻取").
						FontSize(11).
						TextColor(palette.muted).
						SingleLine()
				}
			})

			// 3. Dynamic Scope-Linked KPI Cards
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
				kpiCard(c, ps.kpiZhTitle, ps.kpiZhVal, "字", ps.kpiZhDetail)
				kpiCard(c, ps.kpiEnTitle, ps.kpiEnVal, "词", ps.kpiEnDetail)
				kpiCard(c, ps.kpiKeyTitle, ps.kpiKeyVal, "次", ps.kpiKeyDetail)
				kpiCard(c, ps.kpiVoiTitle, ps.kpiVoiVal, "字词", ps.kpiVoiDetail)
			})

			// 4. Unified Analytics Section (Metric control coupled to Heatmap, Time Chart & Apps)
			ui.Column(c).FillWidth().Gap(9).Children(func() {
				// Metric dimension bar
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					currentMetricIdx := a.metricIndex()
					nextMetricIdx := segmentedControl(c, "metric", metricLabels, currentMetricIdx, false)
					if nextMetricIdx != currentMetricIdx && nextMetricIdx >= 0 && nextMetricIdx < len(metricLabels) {
						a.Metric = metricLabels[nextMetricIdx]
						a.clearHovers()
					}
					ui.Spacer(c)
					if a.Metric == "写作产出" && (a.SelectedApp != "" || !a.timeMode) {
						ui.Row(c).AlignItems(ui.Center).Gap(10).Shrink(0).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
								ui.Box(c).Size(7, 7).Radius(2).Background(palette.accent)
								ui.Text(c, "键盘").FontSize(10.5).TextColor(palette.muted).SingleLine()
							})
							ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
								ui.Box(c).Size(7, 7).Radius(2).Background(palette.voiceBar)
								ui.Text(c, "语音").FontSize(10.5).TextColor(palette.muted).SingleLine()
							})
						})
					}
				})

				// Heatmap card
				a.renderHeatmapCard(c, today, availHeatInnerW, ps)

				// Bottom equal-height two-column analytics cards
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
					// Left card: Time distribution (or App Daily/Monthly Trend when an app is selected)
					ui.Column(c).
						Grow(1).
						MinWidth(0).
						Height(bottomH).
						Padding(13, 16).
						Gap(8).
						Background(palette.surface).
						Border(1, palette.border).
						Radius(10).
						Children(func() {
							if a.SelectedApp != "" {
								atc := a.cache.ensureAppTrend(a.Scope, a.Selected, a.Metric, a.SelectedApp, today)
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
									ui.Text(c, "应用逐日统计").
										FontSize(13).
										FontWeight(600).
										TextColor(palette.ink).
										SingleLine()
									ui.Text(c, a.SelectedApp+" · "+atc.contextLabel).
										Grow(1).
										MinWidth(0).
										FontSize(11).
										FontFeatures("tnum").
										TextColor(palette.muted).
										SingleLine().
										Ellipsis("…")
									if subtlePillButton(c, "trend-clear-app", "返回分时段") {
										a.SelectedApp = ""
										a.clearHovers()
									}
								})
								a.renderAppTrendChart(c, today)
							} else {
								var contextLabel string
								if a.timeMode {
									mc := a.cache.ensureMatrix(a.Scope, a.Selected, a.Year, a.Metric, today)
									contextLabel = mc.contextLabel
								} else {
									hc := a.cache.ensureHours(a.Scope, a.Selected, a.Metric, today)
									contextLabel = hc.contextLabel
								}
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
									ui.Text(c, "分时段分布").
										FontSize(13).
										FontWeight(600).
										TextColor(palette.ink).
										SingleLine()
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
									a.renderMatrixChart(c, today)
								} else {
									a.renderHourChart(c, today)
								}
							}
						})

					// Right card: Apps / Shortcuts scrollable list
					ui.Column(c).
						Grow(1).
						MinWidth(0).
						Height(bottomH).
						Padding(13, 16).
						Gap(8).
						Background(palette.surface).
						Border(1, palette.border).
						Radius(10).
						Children(func() {
							ac := a.cache.ensureApps(a.Scope, a.Selected, a.Metric, today)
							sc := a.cache.ensureShortcuts(a.Scope, a.Selected, today)
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
								cardTitle := "常用应用"
								countLabel := ac.countLabel
								if !a.AppMode {
									cardTitle = "高频快捷键"
									countLabel = sc.countLabel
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
							a.renderDistributionList(c, today)
						})
				})
			})
		})
	})
}
