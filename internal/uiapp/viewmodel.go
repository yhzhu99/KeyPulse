package uiapp

import (
	"fmt"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

var (
	metricLabels   = []string{"写作产出", "中文字数", "英文词数", "物理击键", "快捷键"}
	timeModeLabels = []string{"24 小时", "7 × 24"}
	distModeLabels = []string{"常用应用", "快捷键"}
)

type appRow struct {
	name      string
	summary   string
	tooltip   string
	stats     store.AppStats
	synthetic bool
}

type shortcutRow struct {
	key     string
	count   int
	ratio   float64
	summary string
}

type heatCellData struct {
	key    string
	inSpan bool
	future bool
	value  int
	level  int
}

type heatmapCache struct {
	valid      bool
	gen        uint64
	todayKey   string
	metric     string
	year       int
	cal        calendarWindow
	spans      []monthSpan
	cells      []heatCellData
	peak       int
	total      int
	activeDays int
	headerText string
}

type matrixCache struct {
	valid  bool
	gen    uint64
	metric string
	values [7][24]int
	peak   int
	total  int
}

type hourCache struct {
	valid    bool
	gen      uint64
	metric   string
	selected string
	values   [24]int
	peak     int
	total    int
}

type textMetrics struct {
	ready     bool
	weekdayW  [7]float32
	weekdayH  float32
	monthH    float32
	hourTickW [24]float32
	hourTickH float32
	axisH     float32
}

type dashboardCache struct {
	snapValid       bool
	snapGen         uint64
	snapTodayKey    string
	snapshot        store.Snapshot
	todayStats      store.DayStats
	yesterdayStats  store.DayStats
	streak          int
	years           []int
	yearLabels      []string
	apps            []appRow
	appsPeak        int
	shortcuts       []shortcutRow
	shortcutsTotal  int
	selectedSummary string
	selectedKey     string
	selectedGen     uint64
	todayFormatted  string
	kpiZhVal        string
	kpiZhDetail     string
	kpiEnVal        string
	kpiEnDetail     string
	kpiKeyVal       string
	kpiKeyDetail    string
	kpiStreakVal    string
	kpiStreakDetail string
	appsCountLabel  string
	scCountLabel    string
	heatmap         heatmapCache
	matrix          matrixCache
	hours           hourCache
	metrics         textMetrics
}

func isSyntheticSourceApp(name string) bool {
	return name == store.AppSourceRime || name == store.AppSourceVoxt || name == store.AppSourceOther
}

func (cache *dashboardCache) ensureSnapshot(s *store.Store, now time.Time) {
	now = now.Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayKey := today.Format("2006-01-02")
	gen := s.Generation()
	if cache.snapValid && cache.snapGen == gen && cache.snapTodayKey == todayKey {
		return
	}
	cache.snapValid = true
	cache.snapGen = gen
	cache.snapTodayKey = todayKey
	cache.snapshot = s.ViewSnapshot()
	cache.todayStats, cache.yesterdayStats = s.DayComparison(todayKey)
	cache.streak = s.Streak(now)
	cache.todayFormatted = fmt.Sprintf("%s（%s）", todayKey, weekdayName(today))
	cache.kpiZhVal = formatNumber(cache.todayStats.ZhTotal())
	cache.kpiZhDetail = fmt.Sprintf("Rime %s · 语音 %s", formatNumber(cache.todayStats.RimeZh), formatNumber(cache.todayStats.VoiceZh))
	cache.kpiEnVal = formatNumber(cache.todayStats.EnWordsTotal())
	cache.kpiEnDetail = fmt.Sprintf("键盘 %s · 语音 %s", formatNumber(cache.todayStats.KeyEnWords), formatNumber(cache.todayStats.VoiceEnWords))
	cache.kpiKeyVal = formatNumber(cache.todayStats.Keystrokes)
	cache.kpiKeyDetail = yesterdayComparison(cache.todayStats.Keystrokes, cache.yesterdayStats.Keystrokes)
	cache.kpiStreakVal = formatNumber(cache.streak)
	cache.kpiStreakDetail = fmt.Sprintf("今日语音 %s 字词", formatNumber(cache.todayStats.VoiceTotal()))
	cache.years = availableYears(cache.snapshot, today)
	cache.yearLabels = cache.yearLabels[:0]
	for _, y := range cache.years {
		if y == 0 {
			cache.yearLabels = append(cache.yearLabels, "近一年")
		} else {
			cache.yearLabels = append(cache.yearLabels, fmt.Sprintf("%d", y))
		}
	}
	cache.rebuildApps()
	cache.rebuildShortcuts()
	cache.appsCountLabel = fmt.Sprintf("%d 项", len(cache.apps))
	cache.scCountLabel = fmt.Sprintf("%d 项", len(cache.shortcuts))
}

func (cache *dashboardCache) rebuildApps() {
	rows := cache.apps[:0]
	for key, stats := range cache.snapshot.Apps {
		if stats.Keystrokes == 0 && stats.OutputTotal() == 0 {
			continue
		}
		name := key
		if name == "" {
			name = store.AppSourceOther
		}
		zh := stats.ZhChars + stats.VoiceZh
		en := stats.EnWords + stats.VoiceEnWords
		summary := fmt.Sprintf("中文 %s · 英文 %s · 击键 %s", formatNumber(zh), formatNumber(en), formatNumber(stats.Keystrokes))
		tooltip := fmt.Sprintf("%s · 产出 %s 字词（中文 %s · 英文 %s）· 击键 %s", name, formatNumber(stats.OutputTotal()), formatNumber(zh), formatNumber(en), formatNumber(stats.Keystrokes))
		rows = append(rows, appRow{
			name:      name,
			summary:   summary,
			tooltip:   tooltip,
			stats:     stats,
			synthetic: isSyntheticSourceApp(name),
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		oi, oj := rows[i].stats.OutputTotal(), rows[j].stats.OutputTotal()
		if oi != oj {
			return oi > oj
		}
		if rows[i].stats.Keystrokes != rows[j].stats.Keystrokes {
			return rows[i].stats.Keystrokes > rows[j].stats.Keystrokes
		}
		return rows[i].name < rows[j].name
	})
	peak := 1
	for _, r := range rows {
		if o := r.stats.OutputTotal(); o > peak {
			peak = o
		}
	}
	// If all apps have 0 text output (keystrokes only), scale bars by keystrokes instead.
	if len(rows) > 0 && rows[0].stats.OutputTotal() == 0 {
		for _, r := range rows {
			if r.stats.Keystrokes > peak {
				peak = r.stats.Keystrokes
			}
		}
	}
	cache.apps = rows
	cache.appsPeak = peak
}

func (cache *dashboardCache) rebuildShortcuts() {
	total := 0
	for _, count := range cache.snapshot.Shortcuts {
		total += count
	}
	rows := cache.shortcuts[:0]
	for key, count := range cache.snapshot.Shortcuts {
		if count <= 0 {
			continue
		}
		ratio := 0.0
		if total > 0 {
			ratio = float64(count) / float64(total)
		}
		rows = append(rows, shortcutRow{
			key:     key,
			count:   count,
			ratio:   ratio,
			summary: fmt.Sprintf("%s 次 · %.0f%%", formatNumber(count), ratio*100),
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].count != rows[j].count {
			return rows[i].count > rows[j].count
		}
		return rows[i].key < rows[j].key
	})
	cache.shortcuts = rows
	cache.shortcutsTotal = total
}

func (cache *dashboardCache) ensureSelectedSummary(selected string) string {
	if cache.selectedGen == cache.snapGen && cache.selectedKey == selected && cache.selectedSummary != "" {
		return cache.selectedSummary
	}
	cache.selectedGen = cache.snapGen
	cache.selectedKey = selected
	cache.selectedSummary = formatDaySummary(selected, cache.snapshot)
	return cache.selectedSummary
}

func (cache *dashboardCache) ensureHeatmap(metric string, year int, today time.Time) *heatmapCache {
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	todayKey := today.Format("2006-01-02")
	hc := &cache.heatmap
	if hc.valid && hc.gen == cache.snapGen && hc.todayKey == todayKey && hc.metric == metric && hc.year == year {
		return hc
	}
	cal := buildCalendarWindow(year, today)
	need := cal.weeks * 7
	if cap(hc.cells) < need {
		hc.cells = make([]heatCellData, need)
	} else {
		hc.cells = hc.cells[:need]
	}

	peak, total, active := 0, 0, 0
	for col := 0; col < cal.weeks; col++ {
		for row := 0; row < 7; row++ {
			idx := col*7 + row
			day := cal.gridStart.AddDate(0, 0, idx)
			if day.Before(cal.firstDay) || day.After(cal.lastDay) {
				hc.cells[idx] = heatCellData{}
				continue
			}
			key := day.Format("2006-01-02")
			if day.After(today) {
				hc.cells[idx] = heatCellData{key: key, inSpan: true, future: true}
				continue
			}
			val := metricValue(cache.snapshot.Days[key], metric)
			if val > 0 {
				total += val
				active++
				if val > peak {
					peak = val
				}
			}
			hc.cells[idx] = heatCellData{key: key, inSpan: true, value: val}
		}
	}
	for i := range hc.cells {
		if hc.cells[i].inSpan && !hc.cells[i].future {
			hc.cells[i].level = scaledDayLevel(hc.cells[i].value, peak)
		}
	}

	prefix := "近一年"
	if year > 0 {
		prefix = fmt.Sprintf("%d 年", year)
	}
	hc.valid = true
	hc.gen = cache.snapGen
	hc.todayKey = todayKey
	hc.metric = metric
	hc.year = year
	hc.cal = cal
	hc.spans = monthSpans(cal)
	hc.peak = peak
	hc.total = total
	hc.activeDays = active
	hc.headerText = fmt.Sprintf("%s · %s %s · %d 个活跃日", prefix, formatNumber(total), metricUnit(metric), active)
	return hc
}

func (cache *dashboardCache) ensureHours(metric, selected string) *hourCache {
	hc := &cache.hours
	if hc.valid && hc.gen == cache.snapGen && hc.metric == metric && hc.selected == selected {
		return hc
	}
	day := cache.snapshot.Days[selected]
	peak, total := 0, 0
	for h, st := range day.Hours {
		v := metricHourValue(st, metric)
		hc.values[h] = v
		total += v
		if v > peak {
			peak = v
		}
	}
	hc.valid = true
	hc.gen = cache.snapGen
	hc.metric = metric
	hc.selected = selected
	hc.peak = peak
	hc.total = total
	return hc
}

func (cache *dashboardCache) ensureMatrix(metric string) *matrixCache {
	mc := &cache.matrix
	if mc.valid && mc.gen == cache.snapGen && mc.metric == metric {
		return mc
	}
	var values [7][24]int
	for date, d := range cache.snapshot.Days {
		parsed, err := time.ParseInLocation("2006-01-02", date, time.Local)
		if err != nil {
			continue
		}
		w := weekdayIndex(parsed)
		for h, st := range d.Hours {
			values[w][h] += metricHourValue(st, metric)
		}
	}
	peak, total := 0, 0
	for w := 0; w < 7; w++ {
		for h := 0; h < 24; h++ {
			v := values[w][h]
			total += v
			if v > peak {
				peak = v
			}
		}
	}
	mc.valid = true
	mc.gen = cache.snapGen
	mc.metric = metric
	mc.values = values
	mc.peak = peak
	mc.total = total
	return mc
}

func (cache *dashboardCache) ensureTextMetrics(c *ui.Context) *textMetrics {
	tm := &cache.metrics
	if tm.ready {
		return tm
	}
	for i, label := range weekdays {
		w, h := c.MeasureText(0, ui.Span{Text: label, Size: 10})
		tm.weekdayW[i] = w
		if h > tm.weekdayH {
			tm.weekdayH = h
		}
	}
	_, tm.monthH = c.MeasureText(0, ui.Span{Text: "12月", Size: 10})
	for h := 0; h < 24; h++ {
		w, hh := c.MeasureText(0, ui.Span{Text: fmt.Sprintf("%02d", h), Size: 9.5})
		tm.hourTickW[h] = w
		if hh > tm.hourTickH {
			tm.hourTickH = hh
		}
	}
	_, tm.axisH = c.MeasureText(0, ui.Span{Text: "999", Size: 9.5})
	tm.ready = true
	return tm
}
