package uiapp

import "github.com/egoist/mygo/ui"

var palette = struct{ canvas, surface, border, ink, secondary, muted, emerald, indigo, violet ui.Color }{
	ui.RGB(247, 248, 250), ui.RGB(255, 255, 255), ui.RGB(229, 231, 235), ui.RGB(17, 24, 39), ui.RGB(75, 85, 99), ui.RGB(156, 163, 175), ui.RGB(52, 168, 118), ui.RGB(83, 92, 180), ui.RGB(116, 91, 170),
}

func card(c *ui.Context, title string, value string, detail string) {
	ui.Column(c).Grow(1).Padding(14).Gap(6).Background(palette.surface).Border(1, palette.border).Radius(10).Children(func() {
		ui.Text(c, title).FontSize(12).TextColor(palette.secondary)
		ui.Text(c, value).FontSize(25).Bold().TextColor(palette.ink)
		ui.Text(c, detail).FontSize(11).TextColor(palette.muted)
	})
}
