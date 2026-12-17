package uiapp

import (
	"github.com/egoist/mygo/ui"
)

func (a *App) renderDistributionList(c *ui.Context) {
	if a.AppMode {
		rows := a.cache.apps
		if len(rows) == 0 {
			ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
				ui.Text(c, "暂无应用记录").FontSize(12).TextColor(palette.muted)
			})
			return
		}
		peak := float64(a.cache.appsPeak)
		if peak <= 0 {
			peak = 1
		}
		keystrokesOnly := rows[0].stats.OutputTotal() == 0
		ui.Scroll(c).
			Key("apps-scroll").
			Grow(1).
			FillWidth().
			TrackScroll(&a.appsScroll).
			ScrollbarInsets(2, 0, 2, 0).
			Children(func() {
				ui.Column(c).FillWidth().Padding(0, 10, 4, 0).Gap(10).Children(func() {
					for i, row := range rows {
						val := float64(row.stats.OutputTotal())
						if keystrokesOnly {
							val = float64(row.stats.Keystrokes)
						}
						ratio := val / peak
						nameColor := palette.ink
						barColor := palette.accent
						if row.synthetic {
							nameColor = palette.secondary
							barColor = ui.RGB(100, 116, 139)
						}
						ui.Column(c).Key(i).FillWidth().Gap(4.5).Tooltip(row.tooltip).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, row.name).
									Grow(1).
									MinWidth(0).
									FontSize(12).
									FontWeight(500).
									TextColor(nameColor).
									SingleLine().
									Ellipsis("…")
								ui.Text(c, row.summary).
									Shrink(0).
									FontSize(10.5).
									FontFeatures("tnum").
									TextColor(palette.muted).
									SingleLine()
							})
							progressBar(c, ratio, 5, barColor)
						})
					}
				})
			})
		return
	}

	rows := a.cache.shortcuts
	if len(rows) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
			ui.Text(c, "暂无快捷键记录").FontSize(12).TextColor(palette.muted)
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
