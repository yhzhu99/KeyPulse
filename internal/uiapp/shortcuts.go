package uiapp

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *App) renderDistributionList(c *ui.Context, today time.Time) {
	if a.AppMode {
		ac := a.cache.ensureApps(a.Scope, a.Selected, a.Metric, today)
		rows := ac.rows
		if len(rows) == 0 {
			ui.Column(c).Grow(1).FillWidth().Center().Gap(4).Children(func() {
				ui.Text(c, "该时段暂无分应用记录").FontSize(12).TextColor(palette.muted)
				if ac.legacyScopeNote != "" {
					ui.Text(c, ac.legacyScopeNote).FontSize(10).TextColor(palette.muted).SingleLine().Ellipsis("…")
				}
			})
			return
		}
		peak := float64(ac.peak)
		if peak <= 0 {
			peak = 1
		}
		fallbackOutput := rows[0].primaryVal == 0
		ui.Scroll(c).
			Key("apps-scroll").
			Grow(1).
			FillWidth().
			TrackScroll(&a.appsScroll).
			ScrollbarInsets(2, 0, 2, 0).
			Children(func() {
				ui.Column(c).FillWidth().Padding(0, 10, 4, 0).Gap(6).Children(func() {
					for i, row := range rows {
						val := float64(row.primaryVal)
						if fallbackOutput {
							val = float64(row.stats.OutputTotal())
							if val == 0 {
								val = float64(row.stats.Keystrokes)
							}
						}
						ratio := val / peak
						isSelected := a.SelectedApp == row.name
						nameColor := palette.ink
						barColor := palette.accent
						if row.synthetic {
							nameColor = palette.secondary
							barColor = ui.RGB(100, 116, 139)
						}
						if isSelected {
							nameColor = palette.accent
							barColor = palette.accent
						}
						btn := ui.ButtonBase(c).
							Key(segKey{prefix: "app-row", index: i}).
							FillWidth().
							Padding(4, 6).
							Radius(6).
							Cursor(ui.CursorPointer).
							Tooltip(row.tooltip)
						if isSelected {
							btn = btn.Background(palette.accentSoft).Border(1, palette.accentBorder)
						} else if btn.Hovered() {
							btn = btn.Background(palette.subtleBg)
						}
						btn.Children(func() {
							ui.Column(c).FillWidth().Gap(4).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
									ui.Text(c, row.name).
										Grow(1).
										MinWidth(0).
										FontSize(12).
										FontWeight(500).
										TextColor(nameColor).
										SingleLine().
										Ellipsis("…")
									if row.activeDays > 0 && a.Scope != ScopeDay {
										ui.Text(c, fmt.Sprintf("%d天", row.activeDays)).
											Shrink(0).
											FontSize(10).
											FontFeatures("tnum").
											TextColor(palette.muted).
											SingleLine()
									}
									ui.Text(c, row.summary).
										Shrink(0).
										FontSize(10.5).
										FontFeatures("tnum").
										TextColor(palette.muted).
										SingleLine()
								})
								progressBar(c, ratio, 4.5, barColor)
							})
						})
						if btn.Clicked() {
							if a.SelectedApp == row.name {
								a.SelectedApp = ""
							} else {
								a.SelectedApp = row.name
							}
							a.clearHovers()
						}
					}
					if ac.legacyScopeNote != "" {
						ui.Text(c, ac.legacyScopeNote).
							FontSize(10).
							TextColor(palette.muted).
							Padding(4, 6, 0, 6).
							SingleLine().
							Ellipsis("…")
					}
				})
			})
		return
	}

	sc := a.cache.ensureShortcuts(a.Scope, a.Selected, today)
	rows := sc.rows
	if len(rows) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
			ui.Text(c, "该时段暂无快捷键记录").FontSize(12).TextColor(palette.muted)
		})
		return
	}
	peak := float64(rows[0].count)
	if peak <= 0 {
		peak = 1
	}
	ui.Scroll(c).
		Key("shortcuts-scroll").
		Grow(1).
		FillWidth().
		TrackScroll(&a.shortcutsScroll).
		ScrollbarInsets(2, 0, 2, 0).
		Children(func() {
			ui.Column(c).FillWidth().Padding(0, 10, 4, 0).Gap(8).Children(func() {
				for i, row := range rows {
					ui.Row(c).Key(i).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Box(c).
							Width(64).
							Height(22).
							Radius(5).
							Background(palette.subtleBg).
							Border(1, palette.border).
							Center().
							Shrink(0).
							Children(func() {
								ui.Text(c, row.key).
									FontSize(11).
									FontWeight(500).
									TextColor(palette.ink).
									SingleLine().
									Ellipsis("…")
							})
						ui.Box(c).Grow(1).MinWidth(0).Children(func() {
							progressBar(c, float64(row.count)/peak, 6, palette.indigo)
						})
						ui.Text(c, row.summary).
							Width(78).
							Shrink(0).
							TextAlign(ui.End).
							FontSize(11).
							FontFeatures("tnum").
							TextColor(palette.secondary).
							SingleLine()
					})
				}
			})
		})
}
