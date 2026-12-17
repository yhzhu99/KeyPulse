package uiapp

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

var weekdays = [...]string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}

func weekdayIndex(d time.Time) int {
	w := int(d.Weekday())
	if w == 0 {
		return 6
	}
	return w - 1
}

func metricHourValue(h store.HourStats, m string) int {
	switch m {
	case "中文字数":
		return h.RimeZh + h.VoiceZh
	case "英文词数":
		return h.KeyEnWords + h.VoiceEnWords
	case "物理击键":
		return h.Keystrokes
	case "快捷键":
		return h.Shortcuts
	default:
		return h.OutputTotal()
	}
}

func (a *App) renderHourChart(c *ui.Context) {
	hc := a.cache.ensureHours(a.Metric, a.Selected)
	tm := a.cache.ensureTextMetrics(c)

	var tipLabel string
	var tipW, tipH float32
	if a.hourHoverIdx >= 0 && a.hourHoverIdx < 24 {
		v := hc.values[a.hourHoverIdx]
		tipLabel = fmt.Sprintf("%02d:00–%02d:00 · %s %s", a.hourHoverIdx, (a.hourHoverIdx+1)%24, formatNumber(v), metricUnit(a.Metric))
		tipW, tipH = c.MeasureText(0, ui.Span{Text: tipLabel, Size: 11})
	}
	var peakLabel string
	var peakW float32
	if hc.peak > 0 {
		peakLabel = fmt.Sprintf("峰值 %s", formatNumber(hc.peak))
		peakW, _ = c.MeasureText(0, ui.Span{Text: peakLabel, Size: 9.5})
	}
	var emptyW, emptyH float32
	if hc.total == 0 {
		emptyW, emptyH = c.MeasureText(0, ui.Span{Text: "该日暂无记录", Size: 12})
	}

	box := ui.Box(c).
		Key("hour-chart-canvas").
		Grow(1).
		FillWidth().
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputPointerMove {
				return false
			}
			w := a.hourRect.W
			next := -1
			if w > 0 && ev.X >= 0 && ev.X < w && ev.Y >= 0 && ev.Y < a.hourRect.H {
				idx := int(ev.X / (w / 24))
				if idx >= 0 && idx < 24 {
					next = idx
				}
			}
			if next != a.hourHoverIdx {
				a.hourHoverIdx = next
				return true
			}
			return false
		}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.hourRect = r
			if r.W <= 0 || r.H <= 32 {
				return
			}
			const topPad = float32(16)
			const axisGap = float32(6)
			axisH := tm.hourTickH
			if axisH < 11 {
				axisH = 11
			}
			plotTop := r.Y + topPad
			plotH := r.H - topPad - axisGap - axisH
			if plotH < 28 {
				plotH = 28
			}
			baselineY := plotTop + plotH

			// Subtle horizontal reference grid lines (100%, 50%, 0%).
			p.Line(r.X, plotTop, r.X+r.W, plotTop, 1, palette.gridLine)
			p.Line(r.X, plotTop+plotH*0.5, r.X+r.W, plotTop+plotH*0.5, 1, palette.gridLine)
			p.Line(r.X, baselineY, r.X+r.W, baselineY, 1, palette.border)
			if peakLabel != "" {
				p.Text(r.X+r.W-peakW, r.Y+1, peakLabel, 9.5, palette.muted)
			}

			slotW := r.W / 24
			barW := float32(math.Floor(float64(slotW * 0.60)))
			if barW < 5 {
				barW = 5
			}
			if barW > 14 {
				barW = 14
			}

			peak := hc.peak
			if peak < 1 {
				peak = 1
			}
			ramp := heatRamps[a.Metric]
			if len(ramp) == 0 {
				ramp = heatRamps["写作产出"]
			}

			for h := 0; h < 24; h++ {
				slotX := r.X + float32(h)*slotW
				barX := slotX + (slotW-barW)/2
				if h == a.hourHoverIdx {
					p.Fill(ui.Rect{X: slotX + 1, Y: plotTop, W: max(slotW-2, 2), H: plotH}, ui.RGBA(37, 99, 235, 0.06), 3)
				}
				v := hc.values[h]
				if v <= 0 {
					p.Fill(ui.Rect{X: barX, Y: baselineY - 2, W: barW, H: 2}, palette.track, 1)
					continue
				}
				bh := float32(v) / float32(peak) * (plotH - 3)
				if bh < 3 {
					bh = 3
				}
				level := scaledDayLevel(v, peak)
				p.Fill(ui.Rect{X: barX, Y: baselineY - bh, W: barW, H: bh}, ramp[level], 2.5)
			}

			// Clean evenly-spaced hour ticks along the baseline.
			tickY := baselineY + axisGap
			for _, h := range [9]int{0, 3, 6, 9, 12, 15, 18, 21, 23} {
				label := fmt.Sprintf("%02d", h)
				tw := tm.hourTickW[h]
				tx := r.X + (float32(h)+0.5)*slotW - tw/2
				if tx < r.X {
					tx = r.X
				}
				if tx+tw > r.X+r.W {
					tx = r.X + r.W - tw
				}
				p.Text(tx, tickY, label, 9.5, palette.muted)
			}

			if hc.total == 0 {
				p.Text(r.X+(r.W-emptyW)/2, plotTop+(plotH-emptyH)/2, "该日暂无记录", 12, palette.muted)
			}
		}).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			if tipLabel == "" || a.hourHoverIdx < 0 || a.hourHoverIdx >= 24 || r.W <= 0 {
				return
			}
			const topPad = float32(16)
			const axisGap = float32(6)
			axisH := tm.hourTickH
			if axisH < 11 {
				axisH = 11
			}
			plotTop := r.Y + topPad
			plotH := max(r.H-topPad-axisGap-axisH, 28)
			baselineY := plotTop + plotH
			slotW := r.W / 24
			peak := max(hc.peak, 1)
			v := hc.values[a.hourHoverIdx]
			bh := float32(2)
			if v > 0 {
				bh = max(3, float32(v)/float32(peak)*(plotH-3))
			}
			anchor := ui.Rect{
				X: r.X + float32(a.hourHoverIdx)*slotW,
				Y: baselineY - bh,
				W: slotW,
				H: bh,
			}
			drawFloatingTooltip(p, r, anchor, tipLabel, tipW, tipH, 11)
		})
	if !box.Hovered() {
		a.hourHoverIdx = -1
	}
}

func (a *App) renderMatrixChart(c *ui.Context) {
	mc := a.cache.ensureMatrix(a.Metric)
	tm := a.cache.ensureTextMetrics(c)

	var tipLabel string
	var tipW, tipH float32
	if a.matrixHoverW >= 0 && a.matrixHoverW < 7 && a.matrixHoverH >= 0 && a.matrixHoverH < 24 {
		v := mc.values[a.matrixHoverW][a.matrixHoverH]
		tipLabel = fmt.Sprintf("%s %02d:00 · %s %s", weekdays[a.matrixHoverW], a.matrixHoverH, formatNumber(v), metricUnit(a.Metric))
		tipW, tipH = c.MeasureText(0, ui.Span{Text: tipLabel, Size: 11})
	}

	const labelW = float32(24)
	const labelGap = float32(8)
	const topTickH = float32(15)
	const topGap = float32(5)
	const cellGap = float32(2.5)

	gridGeom := func(r ui.Rect) (gridX, gridY, cellW, cellH float32) {
		gridX = r.X + labelW + labelGap
		gridY = r.Y + topTickH + topGap
		availW := max(r.W-labelW-labelGap, 48)
		availH := max(r.H-topTickH-topGap-2, 42)
		cellW = (availW - 23*cellGap) / 24
		cellH = (availH - 6*cellGap) / 7
		if cellH > 20 {
			cellH = 20
			gridY = r.Y + topTickH + topGap + (availH-(7*cellH+6*cellGap))/2
		}
		return gridX, gridY, cellW, cellH
	}

	box := ui.Box(c).
		Key("matrix-canvas").
		Grow(1).
		FillWidth().
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputPointerMove {
				return false
			}
			r := a.matrixRect
			if r.W <= 0 || r.H <= 0 {
				return false
			}
			gridX, gridY, cellW, cellH := gridGeom(ui.Rect{W: r.W, H: r.H})
			rx := ev.X - gridX
			ry := ev.Y - gridY
			nw, nh := -1, -1
			if rx >= 0 && ry >= 0 {
				h := int(rx / (cellW + cellGap))
				w := int(ry / (cellH + cellGap))
				if w >= 0 && w < 7 && h >= 0 && h < 24 {
					if rx-float32(h)*(cellW+cellGap) <= cellW && ry-float32(w)*(cellH+cellGap) <= cellH {
						nw, nh = w, h
					}
				}
			}
			if nw != a.matrixHoverW || nh != a.matrixHoverH {
				a.matrixHoverW, a.matrixHoverH = nw, nh
				return true
			}
			return false
		}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.matrixRect = r
			if r.W <= 0 || r.H <= 32 {
				return
			}
			gridX, gridY, cellW, cellH := gridGeom(r)
			stepX := cellW + cellGap
			stepY := cellH + cellGap

			// Top hour markers aligned to column centers.
			tickY := r.Y + (topTickH-tm.hourTickH)/2
			for _, h := range [5]int{0, 6, 12, 18, 23} {
				label := fmt.Sprintf("%02d", h)
				tw := tm.hourTickW[h]
				tx := gridX + float32(h)*stepX + cellW/2 - tw/2
				if tx+tw > r.X+r.W {
					tx = r.X + r.W - tw
				}
				p.Text(tx, tickY, label, 9.5, palette.muted)
			}

			peak := max(mc.peak, 1)
			ramp := heatRamps[a.Metric]
			if len(ramp) == 0 {
				ramp = heatRamps["写作产出"]
			}
			for w := 0; w < 7; w++ {
				rowY := gridY + float32(w)*stepY
				lx := gridX - labelGap - tm.weekdayW[w]
				ly := rowY + (cellH-tm.weekdayH)/2
				p.Text(lx, ly, weekdays[w], 10, palette.muted)
				for h := 0; h < 24; h++ {
					rect := ui.Rect{X: gridX + float32(h)*stepX, Y: rowY, W: cellW, H: cellH}
					level := scaledDayLevel(mc.values[w][h], peak)
					p.Fill(rect, ramp[level], 2.5)
				}
			}
			if a.matrixHoverW >= 0 && a.matrixHoverH >= 0 {
				rect := ui.Rect{
					X: gridX + float32(a.matrixHoverH)*stepX,
					Y: gridY + float32(a.matrixHoverW)*stepY,
					W: cellW,
					H: cellH,
				}
				p.Stroke(rect, palette.ink, 2.5, 1.3)
			}
		}).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			if tipLabel == "" || a.matrixHoverW < 0 || a.matrixHoverH < 0 || r.W <= 0 {
				return
			}
			gridX, gridY, cellW, cellH := gridGeom(r)
			anchor := ui.Rect{
				X: gridX + float32(a.matrixHoverH)*(cellW+cellGap),
				Y: gridY + float32(a.matrixHoverW)*(cellH+cellGap),
				W: cellW,
				H: cellH,
			}
			drawFloatingTooltip(p, r, anchor, tipLabel, tipW, tipH, 11)
		})
	if !box.Hovered() {
		a.matrixHoverW, a.matrixHoverH = -1, -1
	}
}
