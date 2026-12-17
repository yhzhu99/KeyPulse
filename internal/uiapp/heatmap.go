package uiapp

import (
	"fmt"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

const (
	heatCellSize = 11
	heatCellGap  = 3
	heatLabelW   = 25
)

var heatRamps = map[string][]ui.Color{
	"写作产出": {ui.RGB(235, 237, 240), ui.RGB(198, 228, 214), ui.RGB(126, 201, 156), ui.RGB(67, 160, 106), ui.RGB(32, 112, 72)},
	"中文字数": {ui.RGB(235, 237, 240), ui.RGB(198, 228, 214), ui.RGB(126, 201, 156), ui.RGB(67, 160, 106), ui.RGB(32, 112, 72)},
	"英文词数": {ui.RGB(235, 237, 240), ui.RGB(216, 203, 232), ui.RGB(181, 153, 207), ui.RGB(143, 111, 176), ui.RGB(96, 65, 133)},
	"物理击键": {ui.RGB(235, 237, 240), ui.RGB(198, 228, 214), ui.RGB(126, 201, 156), ui.RGB(67, 160, 106), ui.RGB(32, 112, 72)},
	"快捷键":  {ui.RGB(235, 237, 240), ui.RGB(216, 203, 232), ui.RGB(181, 153, 207), ui.RGB(143, 111, 176), ui.RGB(96, 65, 133)},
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
	return stats.Keystrokes > 0 || stats.Shortcuts > 0 || stats.OutputTotal() > 0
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
	label string
	cols  int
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
			spans = append(spans, monthSpan{fmt.Sprintf("%d月", month), col - start})
			start, month = col, next
		}
	}
	return append(spans, monthSpan{fmt.Sprintf("%d月", month), cal.weeks - start})
}

func weekdayName(day time.Time) string {
	return [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[day.Weekday()]
}

func formatDaySummary(date string, snapshot store.Snapshot) string {
	stats := snapshot.Days[date]
	weekday := ""
	if parsed, err := time.ParseInLocation("2006-01-02", date, time.Local); err == nil {
		weekday = fmt.Sprintf("（%s）", weekdayName(parsed))
	}
	return fmt.Sprintf("%s%s · 产出 %d 字词（中文 %d · 英文 %d）· 击键 %d 次 · 快捷键 %d 次", date, weekday, stats.OutputTotal(), stats.ZhTotal(), stats.EnWordsTotal(), stats.Keystrokes, stats.Shortcuts)
}

func heatmap(c *ui.Context, snapshot store.Snapshot, metric string, year *int, selected *string) {
	today := time.Now().Local()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	todayKey := today.Format("2006-01-02")
	years := availableYears(snapshot, today)
	if !containsYear(years, *year) {
		*year = 0
	}
	cal := buildCalendarWindow(*year, today)
	peak, total, active := 0, 0, 0
	for d := cal.firstDay; !d.After(cal.lastDay) && !d.After(today); d = d.AddDate(0, 0, 1) {
		value := metricValue(snapshot.Days[d.Format("2006-01-02")], metric)
		if value > 0 {
			total += value
			active++
			if value > peak {
				peak = value
			}
		}
	}
	prefix := "近一年"
	if *year > 0 {
		prefix = fmt.Sprintf("%d 年", *year)
	}
	spans := monthSpans(cal)
	ui.Column(c).Padding(12).Gap(7).Background(palette.surface).Border(1, palette.border).Radius(9).Clip().Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, fmt.Sprintf("%s · %d %s · %d 个活跃日", prefix, total, metricUnit(metric), active)).FontSize(13).Bold()
			ui.Spacer(c)
			for _, value := range years {
				label := "近一年"
				if value > 0 {
					label = fmt.Sprintf("%d", value)
				}
				button := ui.Button(c, label).Key(fmt.Sprintf("year-%d", value)).Padding(3, 8).Radius(11)
				if *year == value {
					button = button.Background(palette.ink).TextColor(palette.surface)
				}
				if button.Clicked() {
					*year = value
					if value == 0 || value == today.Year() {
						*selected = todayKey
					} else {
						*selected = latestActiveDayInYear(snapshot, value, metric, today)
					}
				}
			}
		})
		ui.Row(c).Gap(heatCellGap).Children(func() {
			ui.Box(c).Width(heatLabelW).Height(12)
			ui.Row(c).Gap(heatCellGap).Children(func() {
				for _, span := range spans {
					width := float32(span.cols*heatCellSize + (span.cols-1)*heatCellGap)
					ui.Text(c, span.label).Width(width).SingleLine().FontSize(9).TextColor(palette.muted)
				}
			})
		})
		ui.Row(c).Gap(heatCellGap).Children(func() {
			ui.Column(c).Width(heatLabelW).Gap(heatCellGap).Children(func() {
				for row := 0; row < 7; row++ {
					label := ""
					if row == 0 {
						label = "周一"
					} else if row == 2 {
						label = "周三"
					} else if row == 4 {
						label = "周五"
					}
					ui.Text(c, label).Height(heatCellSize).SingleLine().FontSize(9).TextColor(palette.muted)
				}
			})
			ui.Column(c).Gap(heatCellGap).Children(func() {
				for row := 0; row < 7; row++ {
					ui.Row(c).Gap(heatCellGap).Children(func() {
						for col := 0; col < cal.weeks; col++ {
							day := cal.gridStart.AddDate(0, 0, col*7+row)
							if day.Before(cal.firstDay) || day.After(cal.lastDay) {
								ui.Box(c).Width(heatCellSize).Height(heatCellSize)
								continue
							}
							key := day.Format("2006-01-02")
							if day.After(today) {
								ui.Box(c).Width(heatCellSize).Height(heatCellSize).Radius(2).Background(ui.RGB(245, 246, 248))
								continue
							}
							stats := snapshot.Days[key]
							cell := ui.ButtonBase(c).Key(fmt.Sprintf("heat-%d-%d", row, col)).Width(heatCellSize).Height(heatCellSize).Radius(2).Background(heatColor(metric, scaledDayLevel(metricValue(stats, metric), peak))).Label(key).Tooltip(formatDaySummary(key, snapshot))
							if key == *selected {
								cell = cell.Border(2, palette.ink)
							} else if cell.Hovered() {
								cell = cell.Border(1, palette.secondary)
							}
							if cell.Clicked() {
								*selected = key
							}
						}
					})
				}
			})
		})
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Text(c, formatDaySummary(*selected, snapshot)).FontSize(10).TextColor(palette.secondary)
			if *selected != todayKey && ui.Button(c, "回到今天").Padding(2, 7).Radius(10).Clicked() {
				*selected, *year = todayKey, 0
			}
			ui.Spacer(c)
			ui.Text(c, "少").FontSize(9).TextColor(palette.muted)
			for level := 0; level < 5; level++ {
				ui.Box(c).Width(9).Height(9).Radius(2).Background(heatColor(metric, level))
			}
			ui.Text(c, "多").FontSize(9).TextColor(palette.muted)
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
