package uiapp

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

var heatRamps = map[string][]ui.Color{
	"写作产出": {ui.RGB(235, 238, 244), ui.RGB(210, 227, 252), ui.RGB(147, 189, 249), ui.RGB(75, 137, 240), ui.RGB(30, 82, 197)},
	"中文字数": {ui.RGB(235, 238, 244), ui.RGB(210, 227, 252), ui.RGB(147, 189, 249), ui.RGB(75, 137, 240), ui.RGB(30, 82, 197)},
	"英文词数": {ui.RGB(235, 238, 244), ui.RGB(221, 223, 250), ui.RGB(171, 179, 244), ui.RGB(112, 123, 230), ui.RGB(67, 76, 196)},
	"物理击键": {ui.RGB(235, 238, 244), ui.RGB(210, 227, 252), ui.RGB(147, 189, 249), ui.RGB(75, 137, 240), ui.RGB(30, 82, 197)},
	"快捷键":  {ui.RGB(235, 238, 244), ui.RGB(221, 223, 250), ui.RGB(171, 179, 244), ui.RGB(112, 123, 230), ui.RGB(67, 76, 196)},
}

// scaledDayLevel uses the displayed period peak, so low-volume periods retain contrast.
func scaledDayLevel(value, periodPeak int) int {
	if value <= 0 {
		return 0
	}
	if periodPeak < 4 {
		periodPeak = 4
	}
	ratio := float64(value) / float64(periodPeak)
	switch {
	case ratio <= .25:
		return 1
	case ratio <= .5:
		return 2
	case ratio <= .75:
		return 3
	default:
		return 4
	}
}

func heatLevel(value int) int { return scaledDayLevel(value, 100) }

func heatColor(metric string, level int) ui.Color {
	ramp := heatRamps[metric]
	if len(ramp) == 0 {
		ramp = heatRamps["写作产出"]
	}
	if level < 0 {
		level = 0
	}
	if level >= len(ramp) {
		level = len(ramp) - 1
	}
	return ramp[level]
}

func metricValue(day store.DayStats, metric string) int {
	switch metric {
	case "中文字数":
		return day.ZhTotal()
	case "英文词数":
		return day.EnWordsTotal()
	case "物理击键":
		return day.Keystrokes
	case "快捷键":
		return day.Shortcuts
	default:
		return day.OutputTotal()
	}
}

func metricUnit(metric string) string {
	switch metric {
	case "中文字数":
		return "字"
	case "英文词数":
		return "词"
	case "物理击键":
		return "次击键"
	case "快捷键":
		return "次快捷键"
	default:
		return "字词"
	}
}

func mondayOf(day time.Time) time.Time {
	day = day.Local()
	weekday := int(day.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, 1-weekday)
}

type calendarWindow struct {
	firstDay, lastDay, gridStart time.Time
	weeks                        int
}

func buildCalendarWindow(year int, today time.Time) calendarWindow {
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	first, last := today.AddDate(0, 0, -364), today
	if year > 0 {
		first = time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local)
		last = time.Date(year, time.December, 31, 0, 0, 0, 0, time.Local)
	}
	start := mondayOf(first)
	end := mondayOf(last)
	return calendarWindow{firstDay: first, lastDay: last, gridStart: start, weeks: int(end.Sub(start)/(7*24*time.Hour)) + 1}
}

func dayHasActivity(stats store.DayStats) bool {
	return stats.Keystrokes > 0 || stats.Shortcuts > 0 || stats.OutputTotal() > 0 || stats.AudioMS > 0
}

func parseDateYear(date string) (int, bool) {
	if len(date) != 10 || date[4] != '-' || date[7] != '-' {
		return 0, false
	}
	y := 0
	for i := 0; i < 4; i++ {
		ch := date[i]
		if ch < '0' || ch > '9' {
			return 0, false
		}
		y = y*10 + int(ch-'0')
	}
	return y, y >= 1970 && y <= 9999
}

func availableYears(snapshot store.Snapshot, today time.Time) []int {
	todayKey := today.Local().Format("2006-01-02")
	maxYear := today.Local().Year()
	seen := make(map[int]struct{}, 4)
	for date, stats := range snapshot.Days {
		if !dayHasActivity(stats) {
			continue
		}
		year, ok := parseDateYear(date)
		if !ok || year > maxYear || date > todayKey {
			continue
		}
		seen[year] = struct{}{}
	}
	activeYears := make([]int, 0, len(seen))
	for year := range seen {
		activeYears = append(activeYears, year)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(activeYears)))
	years := make([]int, 0, 1+len(activeYears))
	years = append(years, 0)
	years = append(years, activeYears...)
	return years
}

func containsYear(years []int, target int) bool {
	for _, y := range years {
		if y == target {
			return true
		}
	}
	return false
}

type monthSpan struct {
	label    string
	startCol int
	cols     int
}

func monthSpans(cal calendarWindow) []monthSpan {
	if cal.weeks == 0 {
		return nil
	}
	monthAt := func(col int) time.Month {
		for row := 0; row < 7; row++ {
			d := cal.gridStart.AddDate(0, 0, col*7+row)
			if !d.Before(cal.firstDay) && !d.After(cal.lastDay) {
				return d.Month()
			}
		}
		return cal.gridStart.AddDate(0, 0, col*7).Month()
	}
	var spans []monthSpan
	start, month := 0, monthAt(0)
	for col := 1; col < cal.weeks; col++ {
		if next := monthAt(col); next != month {
			spans = append(spans, monthSpan{label: fmt.Sprintf("%d月", month), startCol: start, cols: col - start})
			start, month = col, next
		}
	}
	return append(spans, monthSpan{label: fmt.Sprintf("%d月", month), startCol: start, cols: cal.weeks - start})
}

func weekdayName(day time.Time) string {
	return [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[day.Weekday()]
}

func topAppForDay(day store.DayStats, metric string) string {
	bestName := ""
	bestVal := -1
	for name, st := range day.Apps {
		if !st.HasActivity() {
			continue
		}
		v := metricAppValue(st, metric)
		if v == 0 {
			v = st.OutputTotal() + st.Keystrokes
		}
		if v > bestVal || (v == bestVal && name < bestName) {
			bestVal = v
			bestName = name
		}
	}
	return bestName
}

func buildDayTooltip(c *ui.Context, date, metric, appFilter string, snapshot store.Snapshot) richTooltip {
	weekday := ""
	if parsed, err := time.ParseInLocation("2006-01-02", date, time.Local); err == nil {
		weekday = fmt.Sprintf("（%s）", weekdayName(parsed))
	}
	title := date + weekday
	day := snapshot.Days[date]

	if appFilter != "" {
		st := day.Apps[appFilter]
		badge := fmt.Sprintf("%s · %s %s", appFilter, formatNumber(metricAppValue(st, metric)), metricUnit(metric))
		if !st.HasActivity() {
			return measureRichTooltip(c, title, appFilter+" · 无记录", nil)
		}
		rows := []tooltipRow{
			{label: "中文", value: fmt.Sprintf("%s 字（Rime %s · 语音 %s）", formatNumber(st.ZhTotal()), formatNumber(st.ZhChars), formatNumber(st.VoiceZh))},
			{label: "英文", value: fmt.Sprintf("%s 词（键盘 %s · 语音 %s）", formatNumber(st.EnWordsTotal()), formatNumber(st.EnWords), formatNumber(st.VoiceEnWords))},
			{label: "击键 / 快捷键", value: fmt.Sprintf("%s 次 · %s 次", formatNumber(st.Keystrokes), formatNumber(st.Shortcuts))},
		}
		if st.AudioMS > 0 {
			rows = append(rows, tooltipRow{label: "语音时长", value: formatAudioDuration(st.AudioMS)})
		}
		return measureRichTooltip(c, title, badge, rows)
	}

	badge := fmt.Sprintf("产出 %s 字词", formatNumber(day.OutputTotal()))
	if !dayHasActivity(day) {
		return measureRichTooltip(c, title, "无记录", nil)
	}
	rows := []tooltipRow{
		{label: "中文", value: fmt.Sprintf("%s 字（Rime %s · 语音 %s）", formatNumber(day.ZhTotal()), formatNumber(day.RimeZh), formatNumber(day.VoiceZh))},
		{label: "英文", value: fmt.Sprintf("%s 词（键盘 %s · 语音 %s）", formatNumber(day.EnWordsTotal()), formatNumber(day.KeyEnWords), formatNumber(day.VoiceEnWords))},
		{label: "击键 / 快捷键", value: fmt.Sprintf("%s 次 · %s 次", formatNumber(day.Keystrokes), formatNumber(day.Shortcuts))},
	}
	if day.AudioMS > 0 {
		rows = append(rows, tooltipRow{label: "语音时长", value: formatAudioDuration(day.AudioMS)})
	}
	if top := topAppForDay(day, metric); top != "" {
		rows = append(rows, tooltipRow{label: "主力应用", value: top})
	}
	return measureRichTooltip(c, title, badge, rows)
}

type heatmapLayout struct {
	weeks    int
	cell     float32
	gap      float32
	radius   float32
	labelW   float32
	labelGap float32
	originX  float32
	gridX    float32
	gridY    float32
	gridW    float32
	gridH    float32
	totalW   float32
	totalH   float32
	monthH   float32
}

// computeHeatmapLayout adaptively scales cell size & gap to the available card
// width and centers the entire heatmap optically with symmetric left/right margins.
func computeHeatmapLayout(availW float32, weeks int) heatmapLayout {
	if weeks <= 0 {
		weeks = 53
	}
	const labelW = float32(24)
	const labelGap = float32(8)
	const monthH = float32(15)
	const monthGap = float32(6)
	leftCol := labelW + labelGap

	gap := float32(3)
	if availW >= 1120 {
		gap = 4
	} else if availW < 760 {
		gap = 2
	}

	gridAvail := availW - leftCol
	if gridAvail < float32(weeks)*8 {
		gridAvail = float32(weeks) * 8
	}
	rawCell := (gridAvail - float32(weeks-1)*gap) / float32(weeks)
	cell := float32(math.Floor(float64(rawCell)))
	if cell < 9 {
		cell = 9
	}
	if cell > 18 {
		cell = 18
	}
	// If rounding down left generous horizontal slack with gap=2, try gap=3 for crisper rhythm.
	if gap == 2 {
		if cand := float32(math.Floor(float64((gridAvail - float32(weeks-1)*3) / float32(weeks)))); cand >= 11 {
			gap = 3
			cell = cand
		}
	}

	gridW := float32(weeks)*cell + float32(weeks-1)*gap
	gridH := 7*cell + 6*gap
	totalW := leftCol + gridW
	originX := float32(math.Floor(float64(availW-totalW) / 2))
	if originX < 0 {
		originX = 0
	}
	radius := float32(2.5)
	if cell >= 13 {
		radius = 3
	}
	return heatmapLayout{
		weeks:    weeks,
		cell:     cell,
		gap:      gap,
		radius:   radius,
		labelW:   labelW,
		labelGap: labelGap,
		originX:  originX,
		gridX:    originX + leftCol,
		gridY:    monthH + monthGap,
		gridW:    gridW,
		gridH:    gridH,
		totalW:   totalW,
		totalH:   monthH + monthGap + gridH + 2,
		monthH:   monthH,
	}
}

func (l heatmapLayout) cellRect(origin ui.Rect, col, row int) ui.Rect {
	step := l.cell + l.gap
	return ui.Rect{
		X: origin.X + l.gridX + float32(col)*step,
		Y: origin.Y + l.gridY + float32(row)*step,
		W: l.cell,
		H: l.cell,
	}
}

func (l heatmapLayout) hitTest(localX, localY float32) (col, row int, ok bool) {
	rx := localX - l.gridX
	ry := localY - l.gridY
	if rx < 0 || ry < 0 || rx >= l.gridW || ry >= l.gridH {
		return 0, 0, false
	}
	step := l.cell + l.gap
	col = int(rx / step)
	row = int(ry / step)
	if col < 0 || col >= l.weeks || row < 0 || row >= 7 {
		return 0, 0, false
	}
	if rx-float32(col)*step > l.cell || ry-float32(row)*step > l.cell {
		return 0, 0, false
	}
	return col, row, true
}

func (a *App) renderHeatmapCard(c *ui.Context, today time.Time, availInnerW float32, ps *periodSummary) {
	todayKey := today.Format("2006-01-02")
	years := a.cache.years
	if !containsYear(years, a.Year) {
		a.Year = 0
	}
	hc := a.cache.ensureHeatmap(a.Metric, a.Year, a.Scope, a.Selected, a.SelectedApp, today)
	tm := a.cache.ensureTextMetrics(c)

	yearIdx := 0
	for i, y := range years {
		if y == a.Year {
			yearIdx = i
			break
		}
	}

	layout := computeHeatmapLayout(availInnerW, hc.cal.weeks)
	a.heatLayout = layout
	if a.heatHoverIdx >= len(hc.cells) {
		a.heatHoverIdx = -1
	}

	var hoverTip richTooltip
	if a.heatHoverIdx >= 0 {
		cell := hc.cells[a.heatHoverIdx]
		if cell.inSpan && !cell.future {
			hoverTip = buildDayTooltip(c, cell.key, a.Metric, a.SelectedApp, a.cache.snapshot)
		}
	}

	ui.Column(c).
		FillWidth().
		Padding(13, 16).
		Gap(9).
		Background(palette.surface).
		Border(1, palette.border).
		Radius(10).
		Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, hc.headerText).
					FontSize(13).
					FontWeight(600).
					FontFeatures("tnum").
					TextColor(palette.ink).
					SingleLine()
				ui.Spacer(c)
				if len(years) > 1 {
					nextIdx := segmentedControl(c, "year", a.cache.yearLabels, yearIdx, true)
					if nextIdx != yearIdx && nextIdx >= 0 && nextIdx < len(years) {
						nextYear := years[nextIdx]
						a.Year = nextYear
						a.clearHovers()
						if nextYear == 0 {
							if a.Scope == ScopeYear {
								a.Scope = ScopeAll
							}
						} else {
							if nextYear == today.Year() {
								a.Selected = todayKey
								a.followToday = true
							} else {
								a.Selected = latestActiveDayInYear(a.cache.snapshot, nextYear, a.Metric, today)
								a.followToday = false
							}
						}
					}
				} else {
					ui.Box(c).Padding(3, 9).Radius(6).Background(palette.subtleBg).Border(1, palette.border).Children(func() {
						ui.Text(c, "近一年").FontSize(11).FontWeight(500).TextColor(palette.secondary).SingleLine()
					})
				}
			})

			canvasBox := ui.Box(c).
				Key("heatmap-canvas").
				FillWidth().
				Height(layout.totalH).
				Cursor(ui.CursorPointer).
				HandleInput(func(ev ui.InputEvent) bool {
					switch ev.Kind {
					case ui.InputPointerMove:
						col, row, ok := a.heatLayout.hitTest(ev.X, ev.Y)
						next := -1
						if ok {
							idx := col*7 + row
							if idx >= 0 && idx < len(hc.cells) && hc.cells[idx].inSpan && !hc.cells[idx].future {
								next = idx
							}
						}
						if next != a.heatHoverIdx {
							a.heatHoverIdx = next
							return true
						}
						return false
					case ui.InputPointerDown:
						if ev.Button != 0 {
							return false
						}
						col, row, ok := a.heatLayout.hitTest(ev.X, ev.Y)
						if !ok {
							return false
						}
						idx := col*7 + row
						if idx >= 0 && idx < len(hc.cells) && hc.cells[idx].inSpan && !hc.cells[idx].future {
							a.selectDate(hc.cells[idx].key, todayKey)
							return true
						}
						return false
					}
					return false
				}).
				Draw(func(p *ui.Painter, r ui.Rect) {
					a.heatRect = r
					l := computeHeatmapLayout(r.W, hc.cal.weeks)
					a.heatLayout = l
					step := l.cell + l.gap

					// Month labels aligned cleanly to each month's first week column.
					monthY := r.Y + (l.monthH-tm.monthH)/2
					lastRight := float32(-1e9)
					for i, span := range hc.spans {
						if i == 0 && span.cols <= 2 && len(hc.spans) > 1 {
							continue
						}
						x := r.X + l.gridX + float32(span.startCol)*step
						if x < lastRight+8 {
							continue
						}
						p.Text(x, monthY, span.label, 10, palette.muted)
						lastRight = x + 22
					}

					// Weekday labels right-aligned and vertically centered to rows 0, 2, 4.
					for _, row := range [3]int{0, 2, 4} {
						x := r.X + l.gridX - l.labelGap - tm.weekdayW[row]
						y := r.Y + l.gridY + float32(row)*step + (l.cell-tm.weekdayH)/2
						p.Text(x, y, weekdays[row], 10, palette.muted)
					}

					// 53x7 cells drawn directly in GPU batch with zero per-cell DOM overhead.
					ramp := heatRamps[a.Metric]
					if len(ramp) == 0 {
						ramp = heatRamps["写作产出"]
					}
					selectedIdx := -1
					for col := 0; col < hc.cal.weeks; col++ {
						cx := r.X + l.gridX + float32(col)*step
						for row := 0; row < 7; row++ {
							idx := col*7 + row
							cell := hc.cells[idx]
							if !cell.inSpan {
								continue
							}
							rect := ui.Rect{X: cx, Y: r.Y + l.gridY + float32(row)*step, W: l.cell, H: l.cell}
							if cell.future {
								p.Fill(rect, palette.futureCell, l.radius)
								continue
							}
							fill := ramp[cell.level]
							if !cell.inActive {
								fill = ui.RGBA(fill.R, fill.G, fill.B, 0.30)
							}
							p.Fill(rect, fill, l.radius)
							if a.Scope == ScopeDay && cell.key == a.Selected {
								selectedIdx = idx
							}
						}
					}
					if a.heatHoverIdx >= 0 && a.heatHoverIdx < len(hc.cells) && a.heatHoverIdx != selectedIdx {
						col, row := a.heatHoverIdx/7, a.heatHoverIdx%7
						p.Stroke(l.cellRect(r, col, row), palette.secondary, l.radius, 1.2)
					}
					if selectedIdx >= 0 {
						col, row := selectedIdx/7, selectedIdx%7
						rect := l.cellRect(r, col, row)
						outer := ui.Rect{X: rect.X - 1.5, Y: rect.Y - 1.5, W: rect.W + 3, H: rect.H + 3}
						p.Stroke(outer, palette.ink, l.radius+1, 1.5)
						p.Stroke(rect, palette.surface, l.radius, 1)
					}
				}).
				DrawOver(func(p *ui.Painter, r ui.Rect) {
					if hoverTip.title == "" || a.heatHoverIdx < 0 || a.heatHoverIdx >= len(hc.cells) {
						return
					}
					l := computeHeatmapLayout(r.W, hc.cal.weeks)
					col, row := a.heatHoverIdx/7, a.heatHoverIdx%7
					anchor := l.cellRect(r, col, row)
					drawRichTooltip(p, r, anchor, hoverTip)
				})
			if !canvasBox.Hovered() {
				a.heatHoverIdx = -1
			}

			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, ps.footerText).
					Grow(1).
					MinWidth(0).
					FontSize(11).
					FontFeatures("tnum").
					TextColor(palette.secondary).
					SingleLine().
					Ellipsis("…")
				ui.Row(c).AlignItems(ui.Center).Gap(4).Shrink(0).Children(func() {
					ui.Text(c, "少").FontSize(10).TextColor(palette.muted).SingleLine()
					for level := 0; level < 5; level++ {
						ui.Box(c).Size(10, 10).Radius(2.5).Background(heatColor(a.Metric, level))
					}
					ui.Text(c, "多").FontSize(10).TextColor(palette.muted).SingleLine()
				})
			})
		})
}

func latestActiveDayInYear(snapshot store.Snapshot, year int, metric string, today time.Time) string {
	prefix := fmt.Sprintf("%04d-", year)
	todayKey := today.Local().Format("2006-01-02")
	bestMetric := ""
	bestAny := ""
	for date, stats := range snapshot.Days {
		if len(date) != 10 || date[:5] != prefix || date > todayKey {
			continue
		}
		if metricValue(stats, metric) > 0 && date > bestMetric {
			bestMetric = date
		}
		if dayHasActivity(stats) && date > bestAny {
			bestAny = date
		}
	}
	if bestMetric != "" {
		return bestMetric
	}
	if bestAny != "" {
		return bestAny
	}
	if year == today.Local().Year() {
		return todayKey
	}
	return fmt.Sprintf("%04d-12-31", year)
}
