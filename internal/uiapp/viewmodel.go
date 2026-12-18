package uiapp

import (
	"fmt"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

type TimeScope int

const (
	ScopeDay TimeScope = iota
	ScopeMonth
	ScopeYear
	ScopeAll
)

var (
	scopeLabels    = []string{"日", "月", "年", "全部"}
	metricLabels   = []string{"写作产出", "中文字数", "英文词数", "物理击键", "快捷键"}
	timeModeLabels = []string{"24 小时", "7 × 24"}
	distModeLabels = []string{"常用应用", "快捷键"}
)

type appRow struct {
	name       string
	activeDays int
	primaryVal int
	summary    string
	tooltip    string
	stats      store.AppStats
	synthetic  bool
}

type shortcutRow struct {
	key     string
	count   int
	ratio   float64
	summary string
}

type heatCellData struct {
	key      string
	inSpan   bool
	future   bool
	inActive bool
	value    int
	level    int
}

type periodSummary struct {
	valid          bool
	gen            uint64
	todayKey       string
	scope          TimeScope
	selected       string
	selectedApp    string
	scopeTag       string
	periodLabel    string
	canStepNext    bool
	showReset      bool
	resetLabel     string
	activeDays     int
	dateRangeLabel string
	// Aggregated metrics
	keystrokes   int
	shortcuts    int
	rimeZh       int
	keyEnWords   int
	voiceZh      int
	voiceEnWords int
	audioMS      int64
	// Preformatted KPI strings
	kpiZhTitle   string
	kpiZhVal     string
	kpiZhDetail  string
	kpiEnTitle   string
	kpiEnVal     string
	kpiEnDetail  string
	kpiKeyTitle  string
	kpiKeyVal    string
	kpiKeyDetail string
	kpiVoiTitle  string
	kpiVoiVal    string
	kpiVoiDetail string
	footerText   string
}

type heatmapCache struct {
	valid      bool
	gen        uint64
	todayKey   string
	metric     string
	year       int
	scope      TimeScope
	monthPref  string
	appFilter  string
	cal        calendarWindow
	spans      []monthSpan
	cells      []heatCellData
	peak       int
	total      int
	activeDays int
	headerText string
}

type matrixCache struct {
	valid        bool
	gen          uint64
	todayKey     string
	scope        TimeScope
	selected     string
	year         int
	metric       string
	stats        [7][24]store.HourStats
	activeDays   [7][24]int
	values       [7][24]int
	peak         int
	total        int
	contextLabel string
}

type hourCache struct {
	valid        bool
	gen          uint64
	todayKey     string
	scope        TimeScope
	selected     string
	metric       string
	stats        [24]store.HourStats
	activeDays   [24]int
	values       [24]int
	keyOutput    [24]int
	voiceOutput  [24]int
	peak         int
	total        int
	contextLabel string
	peakLabel    string
}

type appTrendBar struct {
	key        string
	tick       string
	title      string
	isMonth    bool
	stats      store.AppStats
	value      int
	activeDays int
	selected   bool
}

type appTrendCache struct {
	valid        bool
	gen          uint64
	todayKey     string
	scope        TimeScope
	selected     string
	metric       string
	app          string
	bars         []appTrendBar
	peak         int
	total        int
	activeCount  int
	contextLabel string
	peakLabel    string
}

type appsCache struct {
	valid           bool
	gen             uint64
	todayKey        string
	scope           TimeScope
	selected        string
	metric          string
	rows            []appRow
	peak            int
	countLabel      string
	legacyScopeNote string
}

type shortcutsCache struct {
	valid      bool
	gen        uint64
	todayKey   string
	scope      TimeScope
	selected   string
	rows       []shortcutRow
	total      int
	countLabel string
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
	snapValid    bool
	snapGen      uint64
	snapTodayKey string
	snapshot     store.Snapshot
	streak       int
	streakLabel  string
	years        []int
	yearLabels   []string
	firstDate    string
	lastDate     string
	period       periodSummary
	apps         appsCache
	shortcuts    shortcutsCache
	heatmap      heatmapCache
	matrix       matrixCache
	hours        hourCache
	appTrend     appTrendCache
	metrics      textMetrics
}

func isSyntheticSourceApp(name string) bool {
	return name == store.AppSourceRime || name == store.AppSourceVoxt || name == store.AppSourceOther
}

func metricAppValue(stats store.AppStats, metric string) int {
	switch metric {
	case "中文字数":
		return stats.ZhTotal()
	case "英文词数":
		return stats.EnWordsTotal()
	case "物理击键":
		return stats.Keystrokes
	case "快捷键":
		return stats.Shortcuts
	default:
		return stats.OutputTotal()
	}
}

func parseDateOr(date string, fallback time.Time) time.Time {
	if parsed, err := time.ParseInLocation("2006-01-02", date, time.Local); err == nil {
		return parsed
	}
	return time.Date(fallback.Year(), fallback.Month(), fallback.Day(), 0, 0, 0, 0, time.Local)
}

func dateMatchesScope(date string, scope TimeScope, selected string, todayKey string) bool {
	if len(date) != 10 || date > todayKey {
		return false
	}
	switch scope {
	case ScopeDay:
		return date == selected
	case ScopeMonth:
		return len(selected) >= 7 && date[:7] == selected[:7]
	case ScopeYear:
		return len(selected) >= 4 && date[:4] == selected[:4]
	default:
		return true
	}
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
	cache.streak = s.Streak(now)
	cache.streakLabel = fmt.Sprintf("连续活跃 %s 天", formatNumber(cache.streak))
	cache.years = availableYears(cache.snapshot, today)
	cache.yearLabels = cache.yearLabels[:0]
	for _, y := range cache.years {
		if y == 0 {
			cache.yearLabels = append(cache.yearLabels, "近一年")
		} else {
			cache.yearLabels = append(cache.yearLabels, fmt.Sprintf("%d", y))
		}
	}
	first, last := "", ""
	for date, day := range cache.snapshot.Days {
		if date > todayKey || !dayHasActivity(day) {
			continue
		}
		if first == "" || date < first {
			first = date
		}
		if last == "" || date > last {
			last = date
		}
	}
	cache.firstDate = first
	cache.lastDate = last
}

func (cache *dashboardCache) ensurePeriod(scope TimeScope, selected, selectedApp string, today time.Time) *periodSummary {
	todayKey := today.Format("2006-01-02")
	ps := &cache.period
	if ps.valid && ps.gen == cache.snapGen && ps.todayKey == todayKey &&
		ps.scope == scope && ps.selected == selected && ps.selectedApp == selectedApp {
		return ps
	}
	selTime := parseDateOr(selected, today)

	var (
		keystrokes, shortcuts, rimeZh, keyEn, voiceZh, voiceEn, activeDays int
		audioMS                                                            int64
		prevKeystrokes                                                     int
	)

	addDay := func(day store.DayStats) {
		if selectedApp != "" {
			appStats, ok := day.Apps[selectedApp]
			if !ok || !appStats.HasActivity() {
				return
			}
			keystrokes += appStats.Keystrokes
			shortcuts += appStats.Shortcuts
			rimeZh += appStats.ZhChars
			keyEn += appStats.EnWords
			voiceZh += appStats.VoiceZh
			voiceEn += appStats.VoiceEnWords
			audioMS += appStats.AudioMS
			activeDays++
			return
		}
		if !dayHasActivity(day) {
			return
		}
		keystrokes += day.Keystrokes
		shortcuts += day.Shortcuts
		rimeZh += day.RimeZh
		keyEn += day.KeyEnWords
		voiceZh += day.VoiceZh
		voiceEn += day.VoiceEnWords
		audioMS += day.AudioMS
		activeDays++
	}

	prevDayKey := selTime.AddDate(0, 0, -1).Format("2006-01-02")
	prevMonthPref := time.Date(selTime.Year(), selTime.Month()-1, 1, 0, 0, 0, 0, time.Local).Format("2006-01")
	prevYearPref := fmt.Sprintf("%04d", selTime.Year()-1)

	if scope == ScopeAll && selectedApp != "" {
		// Use cumulative Snapshot.Apps so legacy pre-DayStats.Apps keyboard/Rime totals stay intact.
		if appStats, ok := cache.snapshot.Apps[selectedApp]; ok {
			keystrokes = appStats.Keystrokes
			shortcuts = appStats.Shortcuts
			rimeZh = appStats.ZhChars
			keyEn = appStats.EnWords
			voiceZh = appStats.VoiceZh
			voiceEn = appStats.VoiceEnWords
			audioMS = appStats.AudioMS
		}
		for date, day := range cache.snapshot.Days {
			if date <= todayKey && day.Apps[selectedApp].HasActivity() {
				activeDays++
			}
		}
	} else {
		for date, day := range cache.snapshot.Days {
			if len(date) != 10 || date > todayKey {
				continue
			}
			if dateMatchesScope(date, scope, selected, todayKey) {
				addDay(day)
			}
			switch scope {
			case ScopeDay:
				if date == prevDayKey {
					if selectedApp != "" {
						prevKeystrokes += day.Apps[selectedApp].Keystrokes
					} else {
						prevKeystrokes += day.Keystrokes
					}
				}
			case ScopeMonth:
				if date[:7] == prevMonthPref {
					if selectedApp != "" {
						prevKeystrokes += day.Apps[selectedApp].Keystrokes
					} else {
						prevKeystrokes += day.Keystrokes
					}
				}
			case ScopeYear:
				if date[:4] == prevYearPref {
					if selectedApp != "" {
						prevKeystrokes += day.Apps[selectedApp].Keystrokes
					} else {
						prevKeystrokes += day.Keystrokes
					}
				}
			}
		}
	}

	var prefix, prevLabel, scopeTag, periodLabel, resetLabel string
	var canStepNext, showReset bool
	switch scope {
	case ScopeDay:
		isToday := selected == todayKey
		if isToday {
			prefix = "今日"
			prevLabel = "昨日"
			scopeTag = "今日"
		} else {
			prefix = "当日"
			prevLabel = "前一日"
			scopeTag = selected
			showReset = true
			resetLabel = "回到今日"
		}
		canStepNext = selected < todayKey
		periodLabel = fmt.Sprintf("%s（%s）", selected, weekdayName(selTime))
	case ScopeMonth:
		isCurMonth := selTime.Year() == today.Year() && selTime.Month() == today.Month()
		if isCurMonth {
			prefix = "本月"
			scopeTag = "本月"
		} else {
			prefix = "该月"
			scopeTag = fmt.Sprintf("%04d-%02d", selTime.Year(), selTime.Month())
			showReset = true
			resetLabel = "回到本月"
		}
		prevLabel = "上月"
		canStepNext = selTime.Year() < today.Year() || (selTime.Year() == today.Year() && selTime.Month() < today.Month())
		periodLabel = fmt.Sprintf("%d 年 %d 月", selTime.Year(), selTime.Month())
	case ScopeYear:
		isCurYear := selTime.Year() == today.Year()
		if isCurYear {
			prefix = "今年"
			scopeTag = "今年"
		} else {
			prefix = fmt.Sprintf("%d 年", selTime.Year())
			scopeTag = fmt.Sprintf("%d 年", selTime.Year())
			showReset = true
			resetLabel = "回到今年"
		}
		prevLabel = "上年"
		canStepNext = selTime.Year() < today.Year()
		periodLabel = fmt.Sprintf("%d 年", selTime.Year())
	default:
		prefix = "累计"
		scopeTag = "全部"
		if cache.firstDate != "" && cache.lastDate != "" {
			periodLabel = fmt.Sprintf("全部 · %s 至 %s", cache.firstDate, cache.lastDate)
		} else {
			periodLabel = "全部记录"
		}
	}

	zhTotal := rimeZh + voiceZh
	enTotal := keyEn + voiceEn
	voiceTotal := voiceZh + voiceEn
	outputTotal := zhTotal + enTotal

	var keyDetail string
	switch scope {
	case ScopeDay:
		keyDetail = periodComparison(keystrokes, prevKeystrokes, prevLabel)
	case ScopeMonth, ScopeYear:
		if prevKeystrokes > 0 {
			keyDetail = fmt.Sprintf("%s · 活跃 %d 天", periodComparison(keystrokes, prevKeystrokes, prevLabel), activeDays)
		} else {
			keyDetail = fmt.Sprintf("活跃 %d 天 · 快捷键 %s", activeDays, formatNumber(shortcuts))
		}
	default:
		avgKey := 0
		if activeDays > 0 {
			avgKey = keystrokes / activeDays
		}
		if activeDays > 0 {
			keyDetail = fmt.Sprintf("活跃 %d 天 · 日均 %s", activeDays, formatNumber(avgKey))
		} else {
			keyDetail = "暂无击键记录"
		}
	}

	var voiceDetail string
	if audioMS > 0 {
		voiceDetail = fmt.Sprintf("时长 %s · 快捷键 %s", formatAudioDuration(audioMS), formatNumber(shortcuts))
	} else {
		voiceDetail = fmt.Sprintf("暂无录音 · 快捷键 %s", formatNumber(shortcuts))
	}

	footerPrefix := periodLabel
	if selectedApp != "" {
		footerPrefix = selectedApp + " · " + periodLabel
	}
	footerText := fmt.Sprintf("%s · 产出 %s 字词（中文 %s · 英文 %s）· 击键 %s 次 · 快捷键 %s 次",
		footerPrefix,
		formatNumber(outputTotal),
		formatNumber(zhTotal),
		formatNumber(enTotal),
		formatNumber(keystrokes),
		formatNumber(shortcuts))
	if audioMS > 0 {
		footerText += fmt.Sprintf(" · 语音 %s", formatAudioDuration(audioMS))
	}

	*ps = periodSummary{
		valid:        true,
		gen:          cache.snapGen,
		todayKey:     todayKey,
		scope:        scope,
		selected:     selected,
		selectedApp:  selectedApp,
		scopeTag:     scopeTag,
		periodLabel:  periodLabel,
		canStepNext:  canStepNext,
		showReset:    showReset,
		resetLabel:   resetLabel,
		activeDays:   activeDays,
		keystrokes:   keystrokes,
		shortcuts:    shortcuts,
		rimeZh:       rimeZh,
		keyEnWords:   keyEn,
		voiceZh:      voiceZh,
		voiceEnWords: voiceEn,
		audioMS:      audioMS,
		kpiZhTitle:   prefix + "中文",
		kpiZhVal:     formatNumber(zhTotal),
		kpiZhDetail:  fmt.Sprintf("Rime %s · 语音 %s", formatNumber(rimeZh), formatNumber(voiceZh)),
		kpiEnTitle:   prefix + "英文",
		kpiEnVal:     formatNumber(enTotal),
		kpiEnDetail:  fmt.Sprintf("键盘 %s · 语音 %s", formatNumber(keyEn), formatNumber(voiceEn)),
		kpiKeyTitle:  prefix + "击键",
		kpiKeyVal:    formatNumber(keystrokes),
		kpiKeyDetail: keyDetail,
		kpiVoiTitle:  prefix + "语音",
		kpiVoiVal:    formatNumber(voiceTotal),
		kpiVoiDetail: voiceDetail,
		footerText:   footerText,
	}
	return ps
}

func (cache *dashboardCache) ensureApps(scope TimeScope, selected, metric string, today time.Time) *appsCache {
	todayKey := today.Format("2006-01-02")
	ac := &cache.apps
	if ac.valid && ac.gen == cache.snapGen && ac.todayKey == todayKey &&
		ac.scope == scope && ac.selected == selected && ac.metric == metric {
		return ac
	}

	agg := make(map[string]store.AppStats, 16)
	activeDays := make(map[string]int, 16)
	var periodKeyAndRime, attributedKeyAndRime int

	if scope == ScopeAll {
		for k, st := range cache.snapshot.Apps {
			if st.HasActivity() {
				agg[k] = st
			}
		}
		for date, day := range cache.snapshot.Days {
			if date > todayKey {
				continue
			}
			for appName, st := range day.Apps {
				if st.HasActivity() {
					activeDays[appName]++
				}
			}
		}
	} else {
		for date, day := range cache.snapshot.Days {
			if !dateMatchesScope(date, scope, selected, todayKey) {
				continue
			}
			periodKeyAndRime += day.Keystrokes + day.RimeZh + day.KeyEnWords
			for appName, st := range day.Apps {
				if !st.HasActivity() {
					continue
				}
				attributedKeyAndRime += st.Keystrokes + st.ZhChars + st.EnWords
				cur := agg[appName]
				cur.Keystrokes += st.Keystrokes
				cur.Shortcuts += st.Shortcuts
				cur.ZhChars += st.ZhChars
				cur.EnWords += st.EnWords
				cur.VoiceZh += st.VoiceZh
				cur.VoiceEnWords += st.VoiceEnWords
				cur.AudioMS += st.AudioMS
				agg[appName] = cur
				activeDays[appName]++
			}
		}
	}

	rows := ac.rows[:0]
	for key, stats := range agg {
		if !stats.HasActivity() {
			continue
		}
		name := key
		if name == "" {
			name = store.AppSourceOther
		}
		primary := metricAppValue(stats, metric)
		summary := formatAppSummary(stats, metric)
		tooltip := fmt.Sprintf("%s · 产出 %s（键盘 中%s 英%s · 语音 中%s 英%s）· 击键 %s · 快捷键 %s",
			name,
			formatNumber(stats.OutputTotal()),
			formatNumber(stats.ZhChars),
			formatNumber(stats.EnWords),
			formatNumber(stats.VoiceZh),
			formatNumber(stats.VoiceEnWords),
			formatNumber(stats.Keystrokes),
			formatNumber(stats.Shortcuts))
		if stats.AudioMS > 0 {
			tooltip += " · 语音 " + formatAudioDuration(stats.AudioMS)
		}
		if d := activeDays[key]; d > 0 && scope != ScopeDay {
			tooltip += fmt.Sprintf(" · 活跃 %d 天", d)
		}
		rows = append(rows, appRow{
			name:       name,
			activeDays: activeDays[key],
			primaryVal: primary,
			summary:    summary,
			tooltip:    tooltip,
			stats:      stats,
			synthetic:  isSyntheticSourceApp(name),
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].primaryVal != rows[j].primaryVal {
			return rows[i].primaryVal > rows[j].primaryVal
		}
		if oi, oj := rows[i].stats.OutputTotal(), rows[j].stats.OutputTotal(); oi != oj {
			return oi > oj
		}
		if rows[i].stats.Keystrokes != rows[j].stats.Keystrokes {
			return rows[i].stats.Keystrokes > rows[j].stats.Keystrokes
		}
		return rows[i].name < rows[j].name
	})

	peak := 1
	for _, r := range rows {
		if r.primaryVal > peak {
			peak = r.primaryVal
		}
	}
	if len(rows) > 0 && rows[0].primaryVal == 0 {
		for _, r := range rows {
			if o := r.stats.OutputTotal(); o > peak {
				peak = o
			}
			if r.stats.Keystrokes > peak {
				peak = r.stats.Keystrokes
			}
		}
	}

	legacyNote := ""
	if scope != ScopeAll && periodKeyAndRime > attributedKeyAndRime {
		legacyNote = "部分历史日期的键盘/Rime 数据早于按日分应用记录，仅展示已归因项（切至「全部」可看历史累计）"
	}

	scopeTag := scopeShortTag(scope, selected, today)
	ac.valid = true
	ac.gen = cache.snapGen
	ac.todayKey = todayKey
	ac.scope = scope
	ac.selected = selected
	ac.metric = metric
	ac.rows = rows
	ac.peak = peak
	ac.countLabel = fmt.Sprintf("%s · %d 项", scopeTag, len(rows))
	ac.legacyScopeNote = legacyNote
	return ac
}

func formatAppSummary(stats store.AppStats, metric string) string {
	switch metric {
	case "中文字数":
		return fmt.Sprintf("中文 %s · 击键 %s", formatNumber(stats.ZhTotal()), formatNumber(stats.Keystrokes))
	case "英文词数":
		return fmt.Sprintf("英文 %s · 击键 %s", formatNumber(stats.EnWordsTotal()), formatNumber(stats.Keystrokes))
	case "物理击键":
		return fmt.Sprintf("击键 %s · 产出 %s", formatNumber(stats.Keystrokes), formatNumber(stats.OutputTotal()))
	case "快捷键":
		return fmt.Sprintf("快捷键 %s · 击键 %s", formatNumber(stats.Shortcuts), formatNumber(stats.Keystrokes))
	default:
		return fmt.Sprintf("中 %s · 英 %s · 键 %s", formatNumber(stats.ZhTotal()), formatNumber(stats.EnWordsTotal()), formatNumber(stats.Keystrokes))
	}
}

func scopeShortTag(scope TimeScope, selected string, today time.Time) string {
	todayKey := today.Format("2006-01-02")
	sel := parseDateOr(selected, today)
	switch scope {
	case ScopeDay:
		if selected == todayKey {
			return "今日"
		}
		return selected
	case ScopeMonth:
		if sel.Year() == today.Year() && sel.Month() == today.Month() {
			return "本月"
		}
		return fmt.Sprintf("%d年%d月", sel.Year(), sel.Month())
	case ScopeYear:
		if sel.Year() == today.Year() {
			return "今年"
		}
		return fmt.Sprintf("%d年", sel.Year())
	default:
		return "全部"
	}
}

func (cache *dashboardCache) ensureShortcuts(scope TimeScope, selected string, today time.Time) *shortcutsCache {
	todayKey := today.Format("2006-01-02")
	sc := &cache.shortcuts
	if sc.valid && sc.gen == cache.snapGen && sc.todayKey == todayKey &&
		sc.scope == scope && sc.selected == selected {
		return sc
	}
	counts := make(map[string]int, 24)
	if scope == ScopeAll {
		for k, v := range cache.snapshot.Shortcuts {
			if v > 0 {
				counts[k] = v
			}
		}
	} else {
		for date, day := range cache.snapshot.Days {
			if !dateMatchesScope(date, scope, selected, todayKey) {
				continue
			}
			for k, v := range day.ShortcutCounts {
				if v > 0 {
					counts[k] += v
				}
			}
		}
	}
	total := 0
	for _, count := range counts {
		total += count
	}
	rows := sc.rows[:0]
	for key, count := range counts {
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
	sc.valid = true
	sc.gen = cache.snapGen
	sc.todayKey = todayKey
	sc.scope = scope
	sc.selected = selected
	sc.rows = rows
	sc.total = total
	sc.countLabel = fmt.Sprintf("%s · %d 项", scopeShortTag(scope, selected, today), len(rows))
	return sc
}

func (cache *dashboardCache) ensureHeatmap(metric string, year int, scope TimeScope, selected, appFilter string, today time.Time) *heatmapCache {
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	todayKey := today.Format("2006-01-02")
	monthPref := ""
	if scope == ScopeMonth && len(selected) >= 7 {
		monthPref = selected[:7]
	}
	hc := &cache.heatmap
	if hc.valid && hc.gen == cache.snapGen && hc.todayKey == todayKey &&
		hc.metric == metric && hc.year == year && hc.scope == scope &&
		hc.monthPref == monthPref && hc.appFilter == appFilter {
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
			inActive := true
			if monthPref != "" && key[:7] != monthPref {
				inActive = false
			}
			var val int
			if appFilter != "" {
				val = metricAppValue(cache.snapshot.Days[key].Apps[appFilter], metric)
			} else {
				val = metricValue(cache.snapshot.Days[key], metric)
			}
			if val > 0 {
				if inActive {
					total += val
					active++
				}
				if val > peak {
					peak = val
				}
			}
			hc.cells[idx] = heatCellData{key: key, inSpan: true, inActive: inActive, value: val}
		}
	}
	for i := range hc.cells {
		if hc.cells[i].inSpan && !hc.cells[i].future {
			hc.cells[i].level = scaledDayLevel(hc.cells[i].value, peak)
		}
	}

	prefix := "近一年"
	if monthPref != "" {
		sel := parseDateOr(selected, today)
		prefix = fmt.Sprintf("%d 年 %d 月", sel.Year(), sel.Month())
	} else if year > 0 {
		prefix = fmt.Sprintf("%d 年", year)
	}
	if appFilter != "" {
		prefix = appFilter + " · " + prefix
	}
	hc.valid = true
	hc.gen = cache.snapGen
	hc.todayKey = todayKey
	hc.metric = metric
	hc.year = year
	hc.scope = scope
	hc.monthPref = monthPref
	hc.appFilter = appFilter
	hc.cal = cal
	hc.spans = monthSpans(cal)
	hc.peak = peak
	hc.total = total
	hc.activeDays = active
	hc.headerText = fmt.Sprintf("%s · %s %s · %d 个活跃日", prefix, formatNumber(total), metricUnit(metric), active)
	return hc
}

func (cache *dashboardCache) ensureHours(scope TimeScope, selected, metric string, today time.Time) *hourCache {
	todayKey := today.Format("2006-01-02")
	hc := &cache.hours
	if hc.valid && hc.gen == cache.snapGen && hc.todayKey == todayKey &&
		hc.scope == scope && hc.selected == selected && hc.metric == metric {
		return hc
	}
	var stats [24]store.HourStats
	var active [24]int
	for date, day := range cache.snapshot.Days {
		if !dateMatchesScope(date, scope, selected, todayKey) {
			continue
		}
		for h, st := range day.Hours {
			if st.Keystrokes == 0 && st.Shortcuts == 0 && st.OutputTotal() == 0 && st.AudioMS == 0 {
				continue
			}
			stats[h].Keystrokes += st.Keystrokes
			stats[h].Shortcuts += st.Shortcuts
			stats[h].RimeZh += st.RimeZh
			stats[h].KeyEnWords += st.KeyEnWords
			stats[h].VoiceZh += st.VoiceZh
			stats[h].VoiceEnWords += st.VoiceEnWords
			stats[h].AudioMS += st.AudioMS
			active[h]++
		}
	}
	peak, total := 0, 0
	for h := 0; h < 24; h++ {
		st := stats[h]
		v := metricHourValue(st, metric)
		hc.stats[h] = st
		hc.activeDays[h] = active[h]
		hc.values[h] = v
		hc.keyOutput[h] = st.RimeZh + st.KeyEnWords
		hc.voiceOutput[h] = st.VoiceZh + st.VoiceEnWords
		total += v
		if v > peak {
			peak = v
		}
	}
	hc.valid = true
	hc.gen = cache.snapGen
	hc.todayKey = todayKey
	hc.scope = scope
	hc.selected = selected
	hc.metric = metric
	hc.peak = peak
	hc.total = total
	hc.contextLabel = scopeShortTag(scope, selected, today)
	if scope != ScopeDay {
		hc.contextLabel += "汇总"
	}
	if peak > 0 {
		hc.peakLabel = fmt.Sprintf("峰值 %s", formatNumber(peak))
	} else {
		hc.peakLabel = ""
	}
	return hc
}

func (cache *dashboardCache) ensureMatrix(scope TimeScope, selected string, year int, metric string, today time.Time) *matrixCache {
	todayKey := today.Format("2006-01-02")
	mc := &cache.matrix
	if mc.valid && mc.gen == cache.snapGen && mc.todayKey == todayKey &&
		mc.scope == scope && mc.selected == selected && mc.year == year && mc.metric == metric {
		return mc
	}
	var stats [7][24]store.HourStats
	var active [7][24]int
	rollingStart := today.AddDate(0, 0, -364).Format("2006-01-02")
	yearPref := fmt.Sprintf("%04d", year)

	for date, d := range cache.snapshot.Days {
		if len(date) != 10 || date > todayKey {
			continue
		}
		switch scope {
		case ScopeMonth:
			if len(selected) < 7 || date[:7] != selected[:7] {
				continue
			}
		case ScopeYear:
			if len(selected) < 4 || date[:4] != selected[:4] {
				continue
			}
		case ScopeDay:
			if year > 0 {
				if date[:4] != yearPref {
					continue
				}
			} else if date < rollingStart {
				continue
			}
		case ScopeAll:
			if year > 0 && date[:4] != yearPref {
				continue
			}
		}
		parsed, err := time.ParseInLocation("2006-01-02", date, time.Local)
		if err != nil {
			continue
		}
		w := weekdayIndex(parsed)
		for h, st := range d.Hours {
			if st.Keystrokes == 0 && st.Shortcuts == 0 && st.OutputTotal() == 0 && st.AudioMS == 0 {
				continue
			}
			stats[w][h].Keystrokes += st.Keystrokes
			stats[w][h].Shortcuts += st.Shortcuts
			stats[w][h].RimeZh += st.RimeZh
			stats[w][h].KeyEnWords += st.KeyEnWords
			stats[w][h].VoiceZh += st.VoiceZh
			stats[w][h].VoiceEnWords += st.VoiceEnWords
			stats[w][h].AudioMS += st.AudioMS
			active[w][h]++
		}
	}
	var values [7][24]int
	peak, total := 0, 0
	for w := 0; w < 7; w++ {
		for h := 0; h < 24; h++ {
			v := metricHourValue(stats[w][h], metric)
			values[w][h] = v
			total += v
			if v > peak {
				peak = v
			}
		}
	}
	ctxLabel := "近一年作息"
	switch scope {
	case ScopeMonth:
		ctxLabel = scopeShortTag(scope, selected, today) + "作息"
	case ScopeYear:
		ctxLabel = scopeShortTag(scope, selected, today) + "作息"
	case ScopeAll:
		if year > 0 {
			ctxLabel = fmt.Sprintf("%d 年作息", year)
		} else {
			ctxLabel = "全周期作息"
		}
	case ScopeDay:
		if year > 0 {
			ctxLabel = fmt.Sprintf("%d 年作息", year)
		}
	}
	mc.valid = true
	mc.gen = cache.snapGen
	mc.todayKey = todayKey
	mc.scope = scope
	mc.selected = selected
	mc.year = year
	mc.metric = metric
	mc.stats = stats
	mc.activeDays = active
	mc.values = values
	mc.peak = peak
	mc.total = total
	mc.contextLabel = ctxLabel
	return mc
}

func (cache *dashboardCache) ensureAppTrend(scope TimeScope, selected, metric, app string, today time.Time) *appTrendCache {
	todayKey := today.Format("2006-01-02")
	atc := &cache.appTrend
	if atc.valid && atc.gen == cache.snapGen && atc.todayKey == todayKey &&
		atc.scope == scope && atc.selected == selected && atc.metric == metric && atc.app == app {
		return atc
	}
	sel := parseDateOr(selected, today)
	bars := atc.bars[:0]
	peak, total, activeCount := 0, 0, 0
	var ctxLabel string

	switch scope {
	case ScopeYear:
		ctxLabel = fmt.Sprintf("%d 年各月", sel.Year())
		for m := time.January; m <= time.December; m++ {
			pref := fmt.Sprintf("%04d-%02d", sel.Year(), int(m))
			var agg store.AppStats
			days := 0
			for date, day := range cache.snapshot.Days {
				if len(date) == 10 && date <= todayKey && date[:7] == pref {
					if st, ok := day.Apps[app]; ok && st.HasActivity() {
						agg.Keystrokes += st.Keystrokes
						agg.Shortcuts += st.Shortcuts
						agg.ZhChars += st.ZhChars
						agg.EnWords += st.EnWords
						agg.VoiceZh += st.VoiceZh
						agg.VoiceEnWords += st.VoiceEnWords
						agg.AudioMS += st.AudioMS
						days++
					}
				}
			}
			v := metricAppValue(agg, metric)
			if v > peak {
				peak = v
			}
			total += v
			if days > 0 {
				activeCount += days
			}
			bars = append(bars, appTrendBar{
				key:        pref,
				tick:       fmt.Sprintf("%d月", int(m)),
				title:      fmt.Sprintf("%d 年 %d 月", sel.Year(), int(m)),
				isMonth:    true,
				stats:      agg,
				value:      v,
				activeDays: days,
				selected:   sel.Month() == m,
			})
		}
	case ScopeMonth:
		first := time.Date(sel.Year(), sel.Month(), 1, 0, 0, 0, 0, time.Local)
		daysInMonth := first.AddDate(0, 1, -1).Day()
		ctxLabel = fmt.Sprintf("%d 年 %d 月逐日", sel.Year(), sel.Month())
		for d := 1; d <= daysInMonth; d++ {
			cur := time.Date(sel.Year(), sel.Month(), d, 0, 0, 0, 0, time.Local)
			key := cur.Format("2006-01-02")
			var st store.AppStats
			if key <= todayKey {
				st = cache.snapshot.Days[key].Apps[app]
			}
			v := metricAppValue(st, metric)
			if v > peak {
				peak = v
			}
			total += v
			if st.HasActivity() {
				activeCount++
			}
			bars = append(bars, appTrendBar{
				key:        key,
				tick:       fmt.Sprintf("%d", d),
				title:      fmt.Sprintf("%s（%s）", key, weekdayName(cur)),
				stats:      st,
				value:      v,
				activeDays: boolToInt(st.HasActivity()),
				selected:   key == selected,
			})
		}
	default:
		// ScopeDay / ScopeAll: 30-day rolling daily trend window.
		end := today
		if scope == ScopeDay && sel.Before(today.AddDate(0, 0, -29)) {
			end = sel
		}
		start := end.AddDate(0, 0, -29)
		if end.Equal(today) {
			ctxLabel = "近 30 天逐日"
		} else {
			ctxLabel = fmt.Sprintf("%s 起 30 天", start.Format("01-02"))
		}
		for i := 0; i < 30; i++ {
			cur := start.AddDate(0, 0, i)
			key := cur.Format("2006-01-02")
			st := cache.snapshot.Days[key].Apps[app]
			v := metricAppValue(st, metric)
			if v > peak {
				peak = v
			}
			total += v
			if st.HasActivity() {
				activeCount++
			}
			bars = append(bars, appTrendBar{
				key:        key,
				tick:       cur.Format("01/02"),
				title:      fmt.Sprintf("%s（%s）", key, weekdayName(cur)),
				stats:      st,
				value:      v,
				activeDays: boolToInt(st.HasActivity()),
				selected:   key == selected,
			})
		}
	}

	atc.valid = true
	atc.gen = cache.snapGen
	atc.todayKey = todayKey
	atc.scope = scope
	atc.selected = selected
	atc.metric = metric
	atc.app = app
	atc.bars = bars
	atc.peak = peak
	atc.total = total
	atc.activeCount = activeCount
	atc.contextLabel = ctxLabel
	if peak > 0 {
		atc.peakLabel = fmt.Sprintf("峰值 %s", formatNumber(peak))
	} else {
		atc.peakLabel = ""
	}
	return atc
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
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
