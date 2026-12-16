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
	heatLabelW   = 24
)

var heatRamps = map[string][]ui.Color{
	"综合输入": {
		ui.RGB(235, 237, 240),
		ui.RGB(198, 228, 214),
		ui.RGB(126, 201, 156),
		ui.RGB(67, 160, 106),
		ui.RGB(32, 112, 72),
	},
	"键盘击键": {
		ui.RGB(235, 237, 240),
		ui.RGB(198, 228, 214),
		ui.RGB(126, 201, 156),
		ui.RGB(67, 160, 106),
		ui.RGB(32, 112, 72),
	},
	"Voxt 语音": {
		ui.RGB(235, 237, 240),
		ui.RGB(202, 204, 240),
		ui.RGB(157, 161, 222),
		ui.RGB(105, 110, 190),
		ui.RGB(66, 70, 143),
	},
	"快捷键": {
		ui.RGB(235, 237, 240),
		ui.RGB(216, 203, 232),
		ui.RGB(181, 153, 207),
		ui.RGB(143, 111, 176),
		ui.RGB(96, 65, 133),
	},
}

func heatLevel(value int) int {
	return scaledDayLevel(value, 100)
}

// scaledDayLevel maps a single day's count into GitHub's 0..4 intensity scale
// using dynamic quartiles anchored by the displayed period's daily peak.
func scaledDayLevel(value, periodPeak int) int {
	if value <= 0 {
		return 0
	}
	if periodPeak < 4 {
		periodPeak = 4
	}
	ratio := float64(value) / float64(periodPeak)
	switch {
	case ratio <= 0.25:
		return 1
	case ratio <= 0.50:
		return 2
	case ratio <= 0.75:
		return 3
	default:
		return 4
	}
}

func heatColor(metric string, level int) ui.Color {
	ramp := heatRamps[metric]
	if len(ramp) == 0 {
		ramp = heatRamps["综合输入"]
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
	case "键盘击键":
		return day.Keyboard
	case "Voxt 语音":
		return day.Voice
	case "快捷键":
		return day.Shortcuts
	default:
		return day.Keyboard + day.Voice + day.Shortcuts
	}
}

func metricUnit(metric string) string {
	switch metric {
	case "键盘击键":
		return "次击键"
	case "Voxt 语音":
		return "字语音"
	case "快捷键":
		return "次快捷键"
	default:
		return "次输入"
	}
}

func mondayOfWeek(day time.Time) time.Time {
	day = day.Local()
	weekday := int(day.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -(weekday - 1))
}

func weekdayName(day time.Time) string {
	return [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[day.Weekday()]
}

type calendarWindow struct {
	firstDay  time.Time
	lastDay   time.Time
	gridStart time.Time
	weeks     int
}

func buildCalendarWindow(year int, today time.Time) calendarWindow {
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	var firstDay, lastDay time.Time
	if year <= 0 {
		lastDay = today
		firstDay = today.AddDate(0, 0, -364)
	} else {
		firstDay = time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local)
		lastDay = time.Date(year, time.December, 31, 0, 0, 0, 0, time.Local)
	}
	gridStart := mondayOfWeek(firstDay)
	lastMonday := mondayOfWeek(lastDay)
	weeks := int(lastMonday.Sub(gridStart)/(7*24*time.Hour)) + 1
	if weeks < 1 {
		weeks = 1
	}
	return calendarWindow{
		firstDay:  firstDay,
		lastDay:   lastDay,
		gridStart: gridStart,
		weeks:     weeks,
	}
}

// availableYears returns [0 (rolling last year), currentYear, ...] descending.
func availableYears(snapshot store.Snapshot, today time.Time) []int {
	current := today.Year()
	earliest := current - 1
	for date := range snapshot.Days {
		if parsed, err := time.ParseInLocation("2006-01-02", date, time.Local); err == nil {
			if parsed.Year() < earliest {
				earliest = parsed.Year()
			}
		}
	}
	if current-earliest > 4 {
		earliest = current - 4
	}
	years := []int{0}
	for y := current; y >= earliest; y-- {
		years = append(years, y)
	}
	return years
}

type monthSpan struct {
	label string
	cols  int
}

func monthSpans(cal calendarWindow) []monthSpan {
	if cal.weeks <= 0 {
		return nil
	}
	columnMonth := func(col int) time.Month {
		for row := 0; row < 7; row++ {
			d := cal.gridStart.AddDate(0, 0, col*7+row)
			if !d.Before(cal.firstDay) && !d.After(cal.lastDay) {
				return d.Month()
			}
		}
		return cal.gridStart.AddDate(0, 0, col*7).Month()
	}
	var spans []monthSpan
	currentMonth := columnMonth(0)
	spanStart := 0
	for col := 1; col < cal.weeks; col++ {
		m := columnMonth(col)
		if m != currentMonth {
			spans = append(spans, monthSpan{
				label: fmt.Sprintf("%d月", int(currentMonth)),
				cols:  col - spanStart,
			})
			currentMonth = m
			spanStart = col
		}
	}
	spans = append(spans, monthSpan{
		label: fmt.Sprintf("%d月", int(currentMonth)),
		cols:  cal.weeks - spanStart,
	})
	return spans
}

func formatDaySummary(date string, snapshot store.Snapshot) string {
	stats := snapshot.Days[date]
	weekday := ""
	if parsed, err := time.ParseInLocation("2006-01-02", date, time.Local); err == nil {
		weekday = fmt.Sprintf("（%s）", weekdayName(parsed))
	}
	return fmt.Sprintf("已选 %s%s · 击键 %d（估算 %d 字）· Voxt %d 字（%d 秒）· 快捷键 %d 次",
		date, weekday, stats.Keyboard, stats.Estimated, stats.Voice, stats.AudioMS/1000, stats.Shortcuts)
}

func heatmap(c *ui.Context, snapshot store.Snapshot, metric string, year *int, selected *string) {
	now := time.Now().Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayKey := today.Format("2006-01-02")
	cal := buildCalendarWindow(*year, today)
	spans := monthSpans(cal)
	years := availableYears(snapshot, today)

	// Aggregate per-day totals and daily peak across the displayed period.
	periodTotal := 0
	activeDays := 0
	periodPeak := 0
	for d := cal.firstDay; !d.After(cal.lastDay); d = d.AddDate(0, 0, 1) {
		if d.After(today) {
			break
		}
		v := metricValue(snapshot.Days[d.Format("2006-01-02")], metric)
		if v > 0 {
			periodTotal += v
			activeDays++
			if v > periodPeak {
				periodPeak = v
			}
		}
	}

	titlePrefix := "近一年"
	if *year > 0 {
		titlePrefix = fmt.Sprintf("%d 年", *year)
	}
	headerSummary := fmt.Sprintf("%s · %d %s（%d 个活跃日）", titlePrefix, periodTotal, metricUnit(metric), activeDays)

	ui.Column(c).Padding(14).Gap(8).Background(palette.surface).Border(1, palette.border).Radius(10).Clip().Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, headerSummary).FontSize(14).Bold().TextColor(palette.ink)
			ui.Spacer(c)
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				for _, y := range years {
					label := "近一年"
					if y > 0 {
						label = fmt.Sprintf("%d", y)
					}
					btn := ui.Button(c, label).Key(fmt.Sprintf("year-%d", y)).Padding(3, 9).Radius(12)
					if *year == y {
						btn = btn.Background(palette.ink).TextColor(palette.surface)
					}
					if btn.Clicked() {
						*year = y
						if y == 0 || y == today.Year() {
							*selected = todayKey
						} else {
							*selected = latestActiveDayInYear(snapshot, y)
						}
					}
				}
			})
		})

		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(heatLabelW).Height(12)
			ui.Row(c).Gap(heatCellGap).Children(func() {
				for idx, span := range spans {
					w := float32(span.cols*heatCellSize + (span.cols-1)*heatCellGap)
					label := span.label
					if idx == 0 && span.cols < 2 {
						label = ""
					}
					ui.Text(c, label).Width(w).SingleLine().FontSize(10).TextColor(palette.muted)
				}
			})
		})

		ui.Row(c).Gap(6).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Gap(heatCellGap).Width(heatLabelW).Children(func() {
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
						for column := 0; column < cal.weeks; column++ {
							day := cal.gridStart.AddDate(0, 0, column*7+row)
							if day.Before(cal.firstDay) || day.After(cal.lastDay) {
								ui.Box(c).Width(heatCellSize).Height(heatCellSize)
								continue
							}
							key := day.Format("2006-01-02")
							if day.After(today) {
								ui.Box(c).Key(fmt.Sprintf("heat-fut-%d-%d", row, column)).
									Width(heatCellSize).Height(heatCellSize).Radius(2).
									Background(ui.RGB(245, 246, 248)).
									Tooltip(fmt.Sprintf("%s（%s）· 尚未到来", key, weekdayName(day)))
								continue
							}
							stats := snapshot.Days[key]
							value := metricValue(stats, metric)
							lvl := scaledDayLevel(value, periodPeak)
							cell := ui.ButtonBase(c).Key(fmt.Sprintf("heat-%d-%d", row, column)).
								Width(heatCellSize).Height(heatCellSize).Radius(2).
								Cursor(ui.CursorPointer).
								Background(heatColor(metric, lvl)).
								Label(key).
								Tooltip(fmt.Sprintf("%s（%s）· 击键 %d（估算 %d 字）· Voxt %d 字（%d 秒）· 快捷键 %d 次",
									key, weekdayName(day), stats.Keyboard, stats.Estimated, stats.Voice, stats.AudioMS/1000, stats.Shortcuts))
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

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, formatDaySummary(*selected, snapshot)).FontSize(11).TextColor(palette.secondary)
			if *selected != todayKey {
				if ui.Button(c, "回到今天").Padding(2, 8).Radius(10).Clicked() {
					*selected = todayKey
					if *year > 0 && *year != today.Year() {
						*year = 0
					}
				}
			}
			ui.Spacer(c)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "少").FontSize(10).TextColor(palette.muted)
				for level := 0; level < 5; level++ {
					ui.Box(c).Width(10).Height(10).Radius(2).Background(heatColor(metric, level))
				}
				ui.Text(c, "多").FontSize(10).TextColor(palette.muted)
			})
		})
	})
}

func latestActiveDayInYear(snapshot store.Snapshot, year int) string {
	prefix := fmt.Sprintf("%04d-", year)
	var matches []string
	for date, day := range snapshot.Days {
		if len(date) >= 5 && date[:5] == prefix && (day.Keyboard > 0 || day.Voice > 0 || day.Shortcuts > 0) {
			matches = append(matches, date)
		}
	}
	if len(matches) == 0 {
		return fmt.Sprintf("%04d-01-01", year)
	}
	sort.Strings(matches)
	return matches[len(matches)-1]
}
