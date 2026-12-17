package uiapp

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// palette defines KeyPulse's unified light-first Apple / Swiss Minimalism color tokens.
var palette = struct {
	canvas        ui.Color
	surface       ui.Color
	surfaceHover  ui.Color
	surfaceActive ui.Color
	track         ui.Color
	subtleBg      ui.Color
	border        ui.Color
	borderHover   ui.Color
	gridLine      ui.Color
	ink           ui.Color
	secondary     ui.Color
	muted         ui.Color
	accent        ui.Color
	accentHover   ui.Color
	accentPressed ui.Color
	accentSoft    ui.Color
	indigo        ui.Color
	okDot         ui.Color
	warnDot       ui.Color
	warnBg        ui.Color
	warnBorder    ui.Color
	warnText      ui.Color
	tooltipBg     ui.Color
	tooltipText   ui.Color
	futureCell    ui.Color
}{
	canvas:        ui.RGB(245, 246, 248),
	surface:       ui.RGB(255, 255, 255),
	surfaceHover:  ui.RGB(244, 246, 249),
	surfaceActive: ui.RGB(235, 238, 244),
	track:         ui.RGB(236, 238, 243),
	subtleBg:      ui.RGB(248, 249, 251),
	border:        ui.RGB(228, 231, 237),
	borderHover:   ui.RGB(205, 211, 221),
	gridLine:      ui.RGB(239, 241, 245),
	ink:           ui.RGB(17, 24, 39),
	secondary:     ui.RGB(75, 85, 99),
	muted:         ui.RGB(134, 144, 159),
	accent:        ui.RGB(37, 99, 235),
	accentHover:   ui.RGB(29, 78, 216),
	accentPressed: ui.RGB(30, 64, 175),
	accentSoft:    ui.RGB(239, 246, 255),
	indigo:        ui.RGB(79, 70, 229),
	okDot:         ui.RGB(22, 163, 74),
	warnDot:       ui.RGB(217, 119, 6),
	warnBg:        ui.RGB(255, 251, 235),
	warnBorder:    ui.RGB(253, 230, 138),
	warnText:      ui.RGB(146, 64, 14),
	tooltipBg:     ui.RGB(24, 24, 27),
	tooltipText:   ui.RGB(255, 255, 255),
	futureCell:    ui.RGB(246, 247, 250),
}

var keypulseTheme = func() *ui.Theme {
	t := ui.LightTheme()
	t.Background = palette.canvas
	t.Surface = palette.surface
	t.SurfaceHover = palette.surfaceHover
	t.SurfacePressed = palette.surfaceActive
	t.Border = palette.border
	t.Text = palette.ink
	t.TextMuted = palette.muted
	t.Accent = palette.accent
	t.AccentHover = palette.accentHover
	t.AccentPressed = palette.accentPressed
	t.AccentText = palette.surface
	t.Success = palette.okDot
	t.Warning = palette.warnDot
	t.Inverse = palette.tooltipBg
	t.InverseText = palette.tooltipText
	t.Scrollbar = ui.RGBA(15, 23, 42, 0.22)
	t.ScrollbarWidth = 4
	t.Radius = 8
	t.Spacing = 4
	t.FontSize = 13
	return t
}()

func formatNumber(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	raw := strconv.Itoa(n)
	if len(raw) <= 3 {
		if neg {
			return "-" + raw
		}
		return raw
	}
	var out [24]byte
	pos := len(out)
	digits := 0
	for i := len(raw) - 1; i >= 0; i-- {
		if digits > 0 && digits%3 == 0 {
			pos--
			out[pos] = ','
		}
		pos--
		out[pos] = raw[i]
		digits++
	}
	if neg {
		pos--
		out[pos] = '-'
	}
	return string(out[pos:])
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
			return "与昨日持平"
		}
		return fmt.Sprintf("较昨日 +%s 次", formatNumber(today))
	}
	if today == yesterday {
		return "与昨日持平"
	}
	return fmt.Sprintf("较昨日 %+.0f%%", percent(today, yesterday))
}

func statusDotColor(value string) ui.Color {
	if value == "正常" || value == "已连接" || value == "已安装" {
		return palette.okDot
	}
	return palette.warnDot
}

func kpiCard(c *ui.Context, title, value, unit, detail string) {
	ui.Column(c).
		Grow(1).
		MinWidth(0).
		Padding(13, 15).
		Gap(5).
		Background(palette.surface).
		Border(1, palette.border).
		Radius(10).
		Children(func() {
			ui.Text(c, title).FontSize(11.5).FontWeight(500).TextColor(palette.secondary).SingleLine()
			ui.Row(c).AlignItems(ui.End).Gap(4).Children(func() {
				ui.Text(c, value).
					FontSize(23).
					FontWeight(600).
					FontFeatures("tnum").
					LetterSpacing(-0.4).
					TextColor(palette.ink).
					SingleLine()
				ui.Text(c, unit).
					FontSize(12).
					FontWeight(500).
					TextColor(palette.muted).
					Padding(0, 0, 2.5, 0).
					SingleLine()
			})
			ui.Text(c, detail).
				FontSize(10.5).
				FontFeatures("tnum").
				TextColor(palette.muted).
				SingleLine().
				Ellipsis("…")
		})
}

type segKey struct {
	prefix string
	index  int
}

// segmentedControl renders a calm Apple-style segmented selector with uniform
// font weight across states so selection changes never cause horizontal jitter.
func segmentedControl(c *ui.Context, keyPrefix string, labels []string, active int, compact bool) int {
	chosen := active
	padY := float32(4.5)
	padX := float32(11)
	fontSize := float32(12)
	trackRadius := float32(8)
	segRadius := float32(6)
	if compact {
		padY, padX, fontSize = 3, 9, 11.5
		trackRadius, segRadius = 7, 5
	}
	ui.Row(c).
		AlignItems(ui.Center).
		Padding(2.5).
		Gap(2).
		Background(palette.track).
		Radius(trackRadius).
		Shrink(0).
		Children(func() {
			for i, label := range labels {
				isActive := i == active
				btn := ui.ButtonBase(c).
					Key(segKey{prefix: keyPrefix, index: i}).
					Padding(padY, padX).
					Radius(segRadius).
					Cursor(ui.CursorPointer)
				if isActive {
					btn = btn.
						Background(palette.surface).
						Shadow(0, 1, 2, 0, ui.RGBA(15, 23, 42, 0.08))
				} else if btn.Hovered() {
					btn = btn.Background(ui.RGBA(15, 23, 42, 0.04))
				}
				textColor := palette.secondary
				if isActive || btn.Hovered() {
					textColor = palette.ink
				}
				btn.Children(func() {
					ui.Text(c, label).
						FontSize(fontSize).
						FontWeight(500).
						FontFeatures("tnum").
						TextColor(textColor).
						SingleLine()
				})
				if btn.Clicked() {
					chosen = i
				}
			}
		})
	return chosen
}

func actionButton(c *ui.Context, key, label string) bool {
	btn := ui.ButtonBase(c).
		Key(key).
		Padding(5.5, 12).
		Radius(8).
		Background(palette.surface).
		Border(1, palette.border).
		Cursor(ui.CursorPointer).
		Shrink(0)
	if btn.Pressed() {
		btn = btn.Background(palette.surfaceActive).Border(1, palette.borderHover)
	} else if btn.Hovered() {
		btn = btn.Background(palette.surfaceHover).Border(1, palette.borderHover)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(palette.ink).SingleLine()
	})
	return btn.Clicked()
}

func subtlePillButton(c *ui.Context, key, label string) bool {
	btn := ui.ButtonBase(c).
		Key(key).
		Padding(3.5, 9).
		Radius(6).
		Background(palette.surface).
		Border(1, palette.border).
		Cursor(ui.CursorPointer).
		Shrink(0)
	if btn.Hovered() {
		btn = btn.Background(palette.surfaceHover).Border(1, palette.borderHover)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(palette.accent).SingleLine()
	})
	return btn.Clicked()
}

func progressBar(c *ui.Context, ratio float64, height float32, fill ui.Color) ui.Element {
	clamped := math.Max(0, math.Min(1, ratio))
	radius := height / 2
	return ui.Box(c).FillWidth().Height(height).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, palette.track, radius)
		if clamped <= 0 {
			return
		}
		w := r.W * float32(clamped)
		if w < height {
			w = height
		}
		if w > r.W {
			w = r.W
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, fill, radius)
	})
}

// drawFloatingTooltip draws a clamped Apple-style dark tooltip pill above (or below)
// an anchor rectangle within container bounds.
func drawFloatingTooltip(p *ui.Painter, bounds, anchor ui.Rect, label string, textW, textH, fontSize float32) {
	if label == "" {
		return
	}
	const padX = float32(8)
	const padY = float32(4.5)
	const gap = float32(6)
	pillW := textW + padX*2
	pillH := textH + padY*2
	x := anchor.X + anchor.W/2 - pillW/2
	if x < bounds.X+2 {
		x = bounds.X + 2
	}
	if x+pillW > bounds.X+bounds.W-2 {
		x = bounds.X + bounds.W - pillW - 2
	}
	y := anchor.Y - pillH - gap
	if y < bounds.Y+2 {
		y = anchor.Y + anchor.H + gap
	}
	pill := ui.Rect{X: x, Y: y, W: pillW, H: pillH}
	p.Shadow(pill, 6, 0, 2, 8, 0, ui.RGBA(15, 23, 42, 0.22))
	p.Fill(pill, palette.tooltipBg, 6)
	p.Text(x+padX, y+padY, label, fontSize, palette.tooltipText)
}
