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
	accentBorder  ui.Color
	indigo        ui.Color
	voiceBar      ui.Color
	okDot         ui.Color
	warnDot       ui.Color
	warnBg        ui.Color
	warnBorder    ui.Color
	warnText      ui.Color
	tooltipBg     ui.Color
	tooltipBorder ui.Color
	tooltipText   ui.Color
	tooltipMuted  ui.Color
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
	accentBorder:  ui.RGB(191, 219, 254),
	indigo:        ui.RGB(79, 70, 229),
	voiceBar:      ui.RGB(112, 123, 230),
	okDot:         ui.RGB(22, 163, 74),
	warnDot:       ui.RGB(217, 119, 6),
	warnBg:        ui.RGB(255, 251, 235),
	warnBorder:    ui.RGB(253, 230, 138),
	warnText:      ui.RGB(146, 64, 14),
	tooltipBg:     ui.RGB(20, 24, 31),
	tooltipBorder: ui.RGBA(255, 255, 255, 0.12),
	tooltipText:   ui.RGB(255, 255, 255),
	tooltipMuted:  ui.RGB(156, 163, 175),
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

func formatAudioDuration(ms int64) string {
	if ms <= 0 {
		return "0秒"
	}
	totalSec := int((ms + 500) / 1000)
	if totalSec <= 0 {
		totalSec = 1
	}
	hours := totalSec / 3600
	mins := (totalSec % 3600) / 60
	secs := totalSec % 60
	switch {
	case hours > 0:
		if mins == 0 {
			return fmt.Sprintf("%d小时", hours)
		}
		return fmt.Sprintf("%d小时%d分", hours, mins)
	case mins > 0:
		if secs == 0 {
			return fmt.Sprintf("%d分", mins)
		}
		return fmt.Sprintf("%d分%d秒", mins, secs)
	default:
		return fmt.Sprintf("%d秒", secs)
	}
}

func percent(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a-b) / float64(b) * 100
}

func periodComparison(current, previous int, prevLabel string) string {
	if previous == 0 {
		if current == 0 {
			return "与" + prevLabel + "持平"
		}
		return fmt.Sprintf("较%s +%s 次", prevLabel, formatNumber(current))
	}
	if current == previous {
		return "与" + prevLabel + "持平"
	}
	return fmt.Sprintf("较%s %+.0f%%", prevLabel, percent(current, previous))
}

func yesterdayComparison(today, yesterday int) string {
	return periodComparison(today, yesterday, "昨日")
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
		Padding(12, 14).
		Gap(4.5).
		Background(palette.surface).
		Border(1, palette.border).
		Radius(10).
		Children(func() {
			ui.Text(c, title).FontSize(11.5).FontWeight(500).TextColor(palette.secondary).SingleLine()
			ui.Row(c).AlignItems(ui.End).Gap(4).Children(func() {
				ui.Text(c, value).
					FontSize(22).
					FontWeight(600).
					FontFeatures("tnum").
					LetterSpacing(-0.4).
					TextColor(palette.ink).
					SingleLine()
				ui.Text(c, unit).
					FontSize(11.5).
					FontWeight(500).
					TextColor(palette.muted).
					Padding(0, 0, 2, 0).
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

func stepperButton(c *ui.Context, key, label string, disabled bool) bool {
	btn := ui.ButtonBase(c).
		Key(key).
		Width(24).
		Height(24).
		Radius(6).
		Background(palette.surface).
		Border(1, palette.border).
		Center().
		Shrink(0)
	if !disabled {
		btn = btn.Cursor(ui.CursorPointer)
		if btn.Pressed() {
			btn = btn.Background(palette.surfaceActive).Border(1, palette.borderHover)
		} else if btn.Hovered() {
			btn = btn.Background(palette.surfaceHover).Border(1, palette.borderHover)
		}
	}
	textColor := palette.secondary
	if disabled {
		textColor = palette.borderHover
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(textColor).SingleLine()
	})
	return !disabled && btn.Clicked()
}

func filterChipButton(c *ui.Context, key, label string) bool {
	btn := ui.ButtonBase(c).
		Key(key).
		Padding(3.5, 9).
		Radius(6).
		Background(palette.accentSoft).
		Border(1, palette.accentBorder).
		Cursor(ui.CursorPointer).
		Shrink(0)
	if btn.Hovered() {
		btn = btn.Border(1, palette.accent)
	}
	btn.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(palette.accent).SingleLine()
			ui.Text(c, "×").FontSize(11.5).FontWeight(600).TextColor(palette.accent).SingleLine()
		})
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

type tooltipRow struct {
	label string
	value string
}

type richTooltip struct {
	title     string
	badge     string
	rows      []tooltipRow
	titleW    float32
	badgeW    float32
	titleH    float32
	rowH      float32
	rowLabelW []float32
	rowValW   []float32
	cardW     float32
	cardH     float32
}

func measureRichTooltip(c *ui.Context, title, badge string, rows []tooltipRow) richTooltip {
	const (
		padX     = float32(9)
		padY     = float32(6)
		titleSz  = float32(10.5)
		rowSz    = float32(9.5)
		colGap   = float32(10)
		rowGap   = float32(2.5)
		headGap  = float32(5)
		minWidth = float32(162)
	)
	rt := richTooltip{title: title, badge: badge, rows: rows}
	rt.titleW, rt.titleH = c.MeasureText(0, ui.Span{Text: title, Size: titleSz, Weight: 600})
	if badge != "" {
		rt.badgeW, _ = c.MeasureText(0, ui.Span{Text: badge, Size: rowSz, Weight: 500})
	}
	contentW := rt.titleW
	if badge != "" {
		contentW += colGap + rt.badgeW
	}
	if len(rows) > 0 {
		rt.rowLabelW = make([]float32, len(rows))
		rt.rowValW = make([]float32, len(rows))
		for i, row := range rows {
			lw, lh := c.MeasureText(0, ui.Span{Text: row.label, Size: rowSz})
			vw, vh := c.MeasureText(0, ui.Span{Text: row.value, Size: rowSz})
			rt.rowLabelW[i] = lw
			rt.rowValW[i] = vw
			if lh > rt.rowH {
				rt.rowH = lh
			}
			if vh > rt.rowH {
				rt.rowH = vh
			}
			if w := lw + colGap + vw; w > contentW {
				contentW = w
			}
		}
	}
	if rt.rowH < 12 {
		rt.rowH = 12
	}
	if rt.titleH < 13 {
		rt.titleH = 13
	}
	rt.cardW = contentW + padX*2
	if rt.cardW < minWidth {
		rt.cardW = minWidth
	}
	rt.cardH = padY*2 + rt.titleH
	if len(rows) > 0 {
		rt.cardH += headGap + float32(len(rows))*rt.rowH + float32(len(rows)-1)*rowGap
	}
	return rt
}

// drawRichTooltip paints a clamped Apple-style dark multi-line tooltip card.
// When above/below placement would clip vertically inside bounds, it smoothly
// flips horizontally beside the anchor so dense canvases like heatmaps never
// clip tooltip rows or cover the hovered cell.
func drawRichTooltip(p *ui.Painter, bounds, anchor ui.Rect, rt richTooltip) {
	if rt.title == "" || rt.cardW <= 0 || rt.cardH <= 0 {
		return
	}
	const (
		padX    = float32(9)
		padY    = float32(6)
		gap     = float32(8)
		rowGap  = float32(2.5)
		headGap = float32(5)
		titleSz = float32(10.5)
		rowSz   = float32(9.5)
	)
	var x, y float32
	if anchor.Y-rt.cardH-gap >= bounds.Y+2 {
		x = anchor.X + anchor.W/2 - rt.cardW/2
		y = anchor.Y - rt.cardH - gap
	} else if anchor.Y+anchor.H+gap+rt.cardH <= bounds.Y+bounds.H-2 {
		x = anchor.X + anchor.W/2 - rt.cardW/2
		y = anchor.Y + anchor.H + gap
	} else {
		// Side placement beside the hovered cell/bar.
		if anchor.X+anchor.W+gap+rt.cardW <= bounds.X+bounds.W-2 {
			x = anchor.X + anchor.W + gap
		} else {
			x = anchor.X - rt.cardW - gap
		}
		y = anchor.Y + anchor.H/2 - rt.cardH/2
	}
	if x < bounds.X+2 {
		x = bounds.X + 2
	}
	if x+rt.cardW > bounds.X+bounds.W-2 {
		x = bounds.X + bounds.W - rt.cardW - 2
	}
	if y < bounds.Y+2 {
		y = bounds.Y + 2
	}
	if y+rt.cardH > bounds.Y+bounds.H-2 {
		y = bounds.Y + bounds.H - rt.cardH - 2
	}
	card := ui.Rect{X: x, Y: y, W: rt.cardW, H: rt.cardH}
	p.Shadow(card, 8, 0, 3, 12, 0, ui.RGBA(15, 23, 42, 0.28))
	p.Fill(card, palette.tooltipBg, 8)
	p.Stroke(card, palette.tooltipBorder, 8, 1)

	curY := y + padY
	p.Text(x+padX, curY, rt.title, titleSz, palette.tooltipText)
	if rt.badge != "" {
		bx := x + rt.cardW - padX - rt.badgeW
		p.Text(bx, curY+0.5, rt.badge, rowSz, ui.RGB(147, 197, 253))
	}
	if len(rt.rows) == 0 {
		return
	}
	curY += rt.titleH + headGap*0.45
	p.Line(x+padX, curY, x+rt.cardW-padX, curY, 1, ui.RGBA(255, 255, 255, 0.08))
	curY += headGap * 0.55
	for i, row := range rt.rows {
		p.Text(x+padX, curY, row.label, rowSz, palette.tooltipMuted)
		vx := x + rt.cardW - padX - rt.rowValW[i]
		p.Text(vx, curY, row.value, rowSz, palette.tooltipText)
		curY += rt.rowH + rowGap
	}
}

// drawFloatingTooltip draws a compact single-line dark tooltip pill above (or below)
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
