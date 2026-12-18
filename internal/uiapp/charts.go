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

func buildHourTooltip(c *ui.Context, title string, st store.HourStats, activeDays int, metric string, multiDay bool) richTooltip {
	hasAny := st.Keystrokes > 0 || st.Shortcuts > 0 || st.OutputTotal() > 0 || st.AudioMS > 0
	if !hasAny {
		return measureRichTooltip(c, title, "无记录", nil)
	}
	badge := fmt.Sprintf("产出 %s 字词", formatNumber(st.OutputTotal()))
	if metric != "写作产出" {
		badge = fmt.Sprintf("%s %s", formatNumber(metricHourValue(st, metric)), metricUnit(metric))
	}
	rows := []tooltipRow{
		{label: "中文", value: fmt.Sprintf("%s 字（Rime %s · 语音 %s）", formatNumber(st.ZhTotal()), formatNumber(st.RimeZh), formatNumber(st.VoiceZh))},
		{label: "英文", value: fmt.Sprintf("%s 词（键盘 %s · 语音 %s）", formatNumber(st.EnWordsTotal()), formatNumber(st.KeyEnWords), formatNumber(st.VoiceEnWords))},
		{label: "击键 / 快捷键", value: fmt.Sprintf("%s 次 · %s 次", formatNumber(st.Keystrokes), formatNumber(st.Shortcuts))},
	}
	if st.AudioMS > 0 {
		rows = append(rows, tooltipRow{label: "语音时长", value: formatAudioDuration(st.AudioMS)})
	}
	if multiDay && activeDays > 1 {
		avg := metricHourValue(st, metric) / activeDays
		rows = append(rows, tooltipRow{label: "活跃 / 日均", value: fmt.Sprintf("%d 天 · 日均 %s %s", activeDays, formatNumber(avg), metricUnit(metric))})
	}
	return measureRichTooltip(c, title, badge, rows)
}

func buildAppBarTooltip(c *ui.Context, appName string, bar appTrendBar, metric string) richTooltip {
	st := bar.stats
	if !st.HasActivity() {
		return measureRichTooltip(c, bar.title, appName+" · 无记录", nil)
	}
	badge := fmt.Sprintf("%s %s", formatNumber(metricAppValue(st, metric)), metricUnit(metric))
	rows := []tooltipRow{
		{label: "中文", value: fmt.Sprintf("%s 字（Rime %s · 语音 %s）", formatNumber(st.ZhTotal()), formatNumber(st.ZhChars), formatNumber(st.VoiceZh))},
		{label: "英文", value: fmt.Sprintf("%s 词（键盘 %s · 语音 %s）", formatNumber(st.EnWordsTotal()), formatNumber(st.EnWords), formatNumber(st.VoiceEnWords))},
		{label: "击键 / 快捷键", value: fmt.Sprintf("%s 次 · %s 次", formatNumber(st.Keystrokes), formatNumber(st.Shortcuts))},
	}
	if st.AudioMS > 0 {
		rows = append(rows, tooltipRow{label: "语音时长", value: formatAudioDuration(st.AudioMS)})
	}
	if bar.isMonth && bar.activeDays > 0 {
		rows = append(rows, tooltipRow{label: "活跃天数", value: fmt.Sprintf("%d 天", bar.activeDays)})
	}
	return measureRichTooltip(c, bar.title, badge, rows)
}

func (a *App) renderHourChart(c *ui.Context, today time.Time) {
	hc := a.cache.ensureHours(a.Scope, a.Selected, a.Metric, today)
	tm := a.cache.ensureTextMetrics(c)

	var hoverTip richTooltip
	if a.hourHoverIdx >= 0 && a.hourHoverIdx < 24 {
		h := a.hourHoverIdx
		title := fmt.Sprintf("%02d:00–%02d:00", h, (h+1)%24)
		hoverTip = buildHourTooltip(c, title, hc.stats[h], hc.activeDays[h], a.Metric, a.Scope != ScopeDay)
	}
	var peakW float32
	if hc.peakLabel != "" {
		peakW, _ = c.MeasureText(0, ui.Span{Text: hc.peakLabel, Size: 9.5})
	}
	var emptyW, emptyH float32
	if hc.total == 0 {
		emptyW, emptyH = c.MeasureText(0, ui.Span{Text: "该时段暂无记录", Size: 12})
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
			const topPad = float32(15)
			const axisGap = float32(5)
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
			if hc.peakLabel != "" {
				p.Text(r.X+r.W-peakW, r.Y+1, hc.peakLabel, 9.5, palette.muted)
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
			stacked := a.Metric == "写作产出"

			for h := 0; h < 24; h++ {
				slotX := r.X + float32(h)*slotW
				barX := slotX + (slotW-barW)/2
				if h == a.hourHoverIdx {
					p.Fill(ui.Rect{X: slotX + 1, Y: plotTop, W: max(slotW-2, 2), H: plotH}, ui.RGBA(37, 99, 235, 0.06), 3)
				}
				v := hc.values[h]
				if v <= 0 {
					st := hc.stats[h]
					if st.Keystrokes > 0 || st.Shortcuts > 0 {
						// Subtle tick indicating non-text physical activity in this hour.
						p.Fill(ui.Rect{X: barX, Y: baselineY - 3, W: barW, H: 3}, ui.RGB(148, 163, 184), 1.5)
					} else {
						p.Fill(ui.Rect{X: barX, Y: baselineY - 2, W: barW, H: 2}, palette.track, 1)
					}
					continue
				}
				bh := float32(v) / float32(peak) * (plotH - 3)
				if bh < 3 {
					bh = 3
				}
				if stacked {
					kv := hc.keyOutput[h]
					vv := hc.voiceOutput[h]
					switch {
					case kv > 0 && vv > 0:
						kh := bh * float32(kv) / float32(v)
						if kh < 2 {
							kh = 2
						}
						vh := bh - kh
						if vh < 2 {
							vh = 2
							kh = max(bh-vh, 1)
						}
						p.Fill(ui.Rect{X: barX, Y: baselineY - bh, W: barW, H: bh}, palette.voiceBar, 2.5)
						p.Fill(ui.Rect{X: barX, Y: baselineY - kh, W: barW, H: kh}, palette.accent, 2)
						if bh >= 6 {
							p.Line(barX, baselineY-kh, barX+barW, baselineY-kh, 1, palette.surface)
						}
					case vv > 0:
						p.Fill(ui.Rect{X: barX, Y: baselineY - bh, W: barW, H: bh}, palette.voiceBar, 2.5)
					default:
						p.Fill(ui.Rect{X: barX, Y: baselineY - bh, W: barW, H: bh}, palette.accent, 2.5)
					}
				} else {
					level := scaledDayLevel(v, peak)
					p.Fill(ui.Rect{X: barX, Y: baselineY - bh, W: barW, H: bh}, ramp[level], 2.5)
				}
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
				p.Text(r.X+(r.W-emptyW)/2, plotTop+(plotH-emptyH)/2, "该时段暂无记录", 12, palette.muted)
			}
		}).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			if hoverTip.title == "" || a.hourHoverIdx < 0 || a.hourHoverIdx >= 24 || r.W <= 0 {
				return
			}
			const topPad = float32(15)
			const axisGap = float32(5)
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
			bh := float32(3)
			if v > 0 {
				bh = max(3, float32(v)/float32(peak)*(plotH-3))
			}
			anchor := ui.Rect{
				X: r.X + float32(a.hourHoverIdx)*slotW,
				Y: baselineY - bh,
				W: slotW,
				H: bh,
			}
			drawRichTooltip(p, r, anchor, hoverTip)
		})
	if !box.Hovered() {
		a.hourHoverIdx = -1
	}
}

func (a *App) renderMatrixChart(c *ui.Context, today time.Time) {
	mc := a.cache.ensureMatrix(a.Scope, a.Selected, a.Year, a.Metric, today)
	tm := a.cache.ensureTextMetrics(c)

	var hoverTip richTooltip
	if a.matrixHoverW >= 0 && a.matrixHoverW < 7 && a.matrixHoverH >= 0 && a.matrixHoverH < 24 {
		w, h := a.matrixHoverW, a.matrixHoverH
		title := fmt.Sprintf("%s %02d:00–%02d:00", weekdays[w], h, (h+1)%24)
		hoverTip = buildHourTooltip(c, title, mc.stats[w][h], mc.activeDays[w][h], a.Metric, true)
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
			if hoverTip.title == "" || a.matrixHoverW < 0 || a.matrixHoverH < 0 || r.W <= 0 {
				return
			}
			gridX, gridY, cellW, cellH := gridGeom(r)
			anchor := ui.Rect{
				X: gridX + float32(a.matrixHoverH)*(cellW+cellGap),
				Y: gridY + float32(a.matrixHoverW)*(cellH+cellGap),
				W: cellW,
				H: cellH,
			}
			drawRichTooltip(p, r, anchor, hoverTip)
		})
	if !box.Hovered() {
		a.matrixHoverW, a.matrixHoverH = -1, -1
	}
}

func (a *App) renderAppTrendChart(c *ui.Context, today time.Time) {
	todayKey := today.Format("2006-01-02")
	atc := a.cache.ensureAppTrend(a.Scope, a.Selected, a.Metric, a.SelectedApp, today)
	tm := a.cache.ensureTextMetrics(c)

	n := len(atc.bars)
	if a.appTrendHover >= n {
		a.appTrendHover = -1
	}
	var hoverTip richTooltip
	if a.appTrendHover >= 0 && a.appTrendHover < n {
		hoverTip = buildAppBarTooltip(c, a.SelectedApp, atc.bars[a.appTrendHover], a.Metric)
	}
	var peakW float32
	if atc.peakLabel != "" {
		peakW, _ = c.MeasureText(0, ui.Span{Text: atc.peakLabel, Size: 9.5})
	}
	var emptyW, emptyH float32
	if atc.total == 0 {
		emptyW, emptyH = c.MeasureText(0, ui.Span{Text: "该应用在此范围暂无按日记录", Size: 12})
	}

	box := ui.Box(c).
		Key("app-trend-canvas").
		Grow(1).
		FillWidth().
		Cursor(ui.CursorPointer).
		HandleInput(func(ev ui.InputEvent) bool {
			if n <= 0 || a.appTrendRect.W <= 0 {
				return false
			}
			slotW := a.appTrendRect.W / float32(n)
			switch ev.Kind {
			case ui.InputPointerMove:
				next := -1
				if ev.X >= 0 && ev.X < a.appTrendRect.W && ev.Y >= 0 && ev.Y < a.appTrendRect.H {
					idx := int(ev.X / slotW)
					if idx >= 0 && idx < n {
						next = idx
					}
				}
				if next != a.appTrendHover {
					a.appTrendHover = next
					return true
				}
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				idx := int(ev.X / slotW)
				if idx >= 0 && idx < n {
					bar := atc.bars[idx]
					if bar.isMonth {
						target := bar.key + "-01"
						if bar.key == todayKey[:7] {
							target = todayKey
							a.followToday = true
						} else {
							a.followToday = false
						}
						a.Selected = target
						a.Scope = ScopeMonth
						a.clearHovers()
						return true
					}
					if bar.key <= todayKey {
						a.selectDate(bar.key, todayKey)
						return true
					}
				}
			}
			return false
		}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.appTrendRect = r
			if r.W <= 0 || r.H <= 32 || n == 0 {
				return
			}
			const topPad = float32(15)
			const axisGap = float32(5)
			axisH := tm.hourTickH
			if axisH < 11 {
				axisH = 11
			}
			plotTop := r.Y + topPad
			plotH := max(r.H-topPad-axisGap-axisH, 28)
			baselineY := plotTop + plotH

			p.Line(r.X, plotTop, r.X+r.W, plotTop, 1, palette.gridLine)
			p.Line(r.X, plotTop+plotH*0.5, r.X+r.W, plotTop+plotH*0.5, 1, palette.gridLine)
			p.Line(r.X, baselineY, r.X+r.W, baselineY, 1, palette.border)
			if atc.peakLabel != "" {
				p.Text(r.X+r.W-peakW, r.Y+1, atc.peakLabel, 9.5, palette.muted)
			}

			slotW := r.W / float32(n)
			barW := float32(math.Floor(float64(slotW * 0.62)))
			if barW < 4 {
				barW = 4
			}
			if barW > 18 {
				barW = 18
			}
			peak := max(atc.peak, 1)
			ramp := heatRamps[a.Metric]
			if len(ramp) == 0 {
				ramp = heatRamps["写作产出"]
			}
			stacked := a.Metric == "写作产出"

			for i, bar := range atc.bars {
				slotX := r.X + float32(i)*slotW
				barX := slotX + (slotW-barW)/2
				if i == a.appTrendHover {
					p.Fill(ui.Rect{X: slotX + 1, Y: plotTop, W: max(slotW-2, 2), H: plotH}, ui.RGBA(37, 99, 235, 0.06), 3)
				}
				v := bar.value
				if v <= 0 {
					if bar.stats.HasActivity() {
						p.Fill(ui.Rect{X: barX, Y: baselineY - 3, W: barW, H: 3}, ui.RGB(148, 163, 184), 1.5)
					} else {
						p.Fill(ui.Rect{X: barX, Y: baselineY - 2, W: barW, H: 2}, palette.track, 1)
					}
					continue
				}
				bh := max(3, float32(v)/float32(peak)*(plotH-3))
				barRect := ui.Rect{X: barX, Y: baselineY - bh, W: barW, H: bh}
				if stacked {
					kv := bar.stats.ZhChars + bar.stats.EnWords
					vv := bar.stats.VoiceTotal()
					switch {
					case kv > 0 && vv > 0:
						kh := max(2, bh*float32(kv)/float32(v))
						if bh-kh < 2 {
							kh = max(bh-2, 1)
						}
						p.Fill(barRect, palette.voiceBar, 2.5)
						p.Fill(ui.Rect{X: barX, Y: baselineY - kh, W: barW, H: kh}, palette.accent, 2)
						if bh >= 6 {
							p.Line(barX, baselineY-kh, barX+barW, baselineY-kh, 1, palette.surface)
						}
					case vv > 0:
						p.Fill(barRect, palette.voiceBar, 2.5)
					default:
						p.Fill(barRect, palette.accent, 2.5)
					}
				} else {
					p.Fill(barRect, ramp[scaledDayLevel(v, peak)], 2.5)
				}
				if bar.selected {
					p.Stroke(barRect, palette.ink, 2.5, 1.2)
				}
			}

			// Evenly spaced X ticks (~6 labels max).
			tickY := baselineY + axisGap
			step := 1
			if n > 12 {
				step = 5
			} else if n > 8 {
				step = 2
			}
			for i := 0; i < n; i++ {
				if i != 0 && i != n-1 && i%step != 0 {
					continue
				}
				if i != n-1 && n-1-i < step/2+1 && n > 12 {
					continue
				}
				label := atc.bars[i].tick
				tw, _ := p.MeasureText(0, ui.Span{Text: label, Size: 9.5})
				tx := r.X + (float32(i)+0.5)*slotW - tw/2
				if tx < r.X {
					tx = r.X
				}
				if tx+tw > r.X+r.W {
					tx = r.X + r.W - tw
				}
				p.Text(tx, tickY, label, 9.5, palette.muted)
			}

			if atc.total == 0 {
				p.Text(r.X+(r.W-emptyW)/2, plotTop+(plotH-emptyH)/2, "该应用在此范围暂无按日记录", 12, palette.muted)
			}
		}).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			if hoverTip.title == "" || a.appTrendHover < 0 || a.appTrendHover >= n || r.W <= 0 {
				return
			}
			const topPad = float32(15)
			const axisGap = float32(5)
			axisH := tm.hourTickH
			if axisH < 11 {
				axisH = 11
			}
			plotTop := r.Y + topPad
			plotH := max(r.H-topPad-axisGap-axisH, 28)
			baselineY := plotTop + plotH
			slotW := r.W / float32(n)
			peak := max(atc.peak, 1)
			v := atc.bars[a.appTrendHover].value
			bh := float32(3)
			if v > 0 {
				bh = max(3, float32(v)/float32(peak)*(plotH-3))
			}
			anchor := ui.Rect{
				X: r.X + float32(a.appTrendHover)*slotW,
				Y: baselineY - bh,
				W: slotW,
				H: bh,
			}
			drawRichTooltip(p, r, anchor, hoverTip)
		})
	if !box.Hovered() {
		a.appTrendHover = -1
	}
}
