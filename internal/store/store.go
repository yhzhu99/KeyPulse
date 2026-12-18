package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	CurrentVersion = 2

	AppSourceRime  = "Rime 输入"
	AppSourceVoxt  = "Voxt 语音"
	AppSourceOther = "其他应用"
)

type DayStats struct {
	Keystrokes     int                 `json:"keystrokes"`
	Shortcuts      int                 `json:"shortcuts"`
	RimeZh         int                 `json:"rime_zh"`
	KeyEnWords     int                 `json:"key_en_words"`
	VoiceZh        int                 `json:"voice_zh"`
	VoiceEnWords   int                 `json:"voice_en_words"`
	AudioMS        int64               `json:"audio_ms"`
	Hours          [24]HourStats       `json:"hours"`
	ShortcutCounts map[string]int      `json:"shortcut_counts,omitempty"`
	Apps           map[string]AppStats `json:"apps,omitempty"`
}

type HourStats struct {
	Keystrokes   int   `json:"keystrokes"`
	Shortcuts    int   `json:"shortcuts"`
	RimeZh       int   `json:"rime_zh"`
	KeyEnWords   int   `json:"key_en_words"`
	VoiceZh      int   `json:"voice_zh"`
	VoiceEnWords int   `json:"voice_en_words"`
	AudioMS      int64 `json:"audio_ms"`
}

func (d DayStats) ZhTotal() int       { return d.RimeZh + d.VoiceZh }
func (d DayStats) EnWordsTotal() int  { return d.KeyEnWords + d.VoiceEnWords }
func (d DayStats) OutputTotal() int   { return d.ZhTotal() + d.EnWordsTotal() }
func (d DayStats) VoiceTotal() int    { return d.VoiceZh + d.VoiceEnWords }
func (h HourStats) ZhTotal() int      { return h.RimeZh + h.VoiceZh }
func (h HourStats) EnWordsTotal() int { return h.KeyEnWords + h.VoiceEnWords }
func (h HourStats) OutputTotal() int  { return h.ZhTotal() + h.EnWordsTotal() }
func (h HourStats) VoiceTotal() int   { return h.VoiceZh + h.VoiceEnWords }

type AppStats struct {
	Keystrokes   int   `json:"keystrokes"`
	Shortcuts    int   `json:"shortcuts,omitempty"`
	ZhChars      int   `json:"zh_chars"`
	EnWords      int   `json:"en_words"`
	VoiceZh      int   `json:"voice_zh"`
	VoiceEnWords int   `json:"voice_en_words"`
	AudioMS      int64 `json:"audio_ms,omitempty"`
}

func (a AppStats) ZhTotal() int      { return a.ZhChars + a.VoiceZh }
func (a AppStats) EnWordsTotal() int { return a.EnWords + a.VoiceEnWords }
func (a AppStats) VoiceTotal() int   { return a.VoiceZh + a.VoiceEnWords }
func (a AppStats) OutputTotal() int  { return a.ZhChars + a.EnWords + a.VoiceZh + a.VoiceEnWords }
func (a AppStats) HasActivity() bool {
	return a.Keystrokes > 0 || a.Shortcuts > 0 || a.OutputTotal() > 0 || a.AudioMS > 0
}

type Snapshot struct {
	Version             int                 `json:"version"`
	Days                map[string]DayStats `json:"days"`
	Shortcuts           map[string]int      `json:"shortcuts"`
	Apps                map[string]AppStats `json:"apps"`
	VoxtIDs             map[string]bool     `json:"voxt_ids"`
	VoiceAppsBackfilled bool                `json:"voice_apps_backfilled,omitempty"`
}

type Store struct {
	mu         sync.RWMutex
	persistMu  sync.Mutex
	encodeBuf  bytes.Buffer
	path       string
	data       Snapshot
	dirty      bool
	generation atomic.Uint64
	timer      *time.Timer
}

func New(path string) (*Store, error) {
	if path == "" {
		path = DefaultPath()
	}
	s := &Store{path: path, data: Snapshot{
		Version:   CurrentVersion,
		Days:      map[string]DayStats{},
		Shortcuts: map[string]int{},
		Apps:      map[string]AppStats{},
		VoxtIDs:   map[string]bool{},
	}}
	contents, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data.VoiceAppsBackfilled = true
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var versionProbe struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(contents, &versionProbe); err != nil {
		return nil, err
	}
	if versionProbe.Version < CurrentVersion {
		var legacy legacySnapshot
		if err := json.Unmarshal(contents, &legacy); err != nil {
			return nil, err
		}
		s.data = migrateLegacy(legacy)
		s.dirty = true
		return s, nil
	}
	if err := json.Unmarshal(contents, &s.data); err != nil {
		return nil, err
	}
	s.migrate()
	return s, nil
}

func DefaultPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "KeyPulse", "stats.json")
}

func (s *Store) migrate() {
	if s.data.Days == nil {
		s.data.Days = map[string]DayStats{}
	}
	if s.data.Shortcuts == nil {
		s.data.Shortcuts = map[string]int{}
	}
	if s.data.Apps == nil {
		s.data.Apps = map[string]AppStats{}
	}
	if s.data.VoxtIDs == nil {
		s.data.VoxtIDs = map[string]bool{}
	}
	if s.data.Version < 2 {
		// Legacy JSON is decoded through the compatibility fields below.
		s.data.VoxtIDs = map[string]bool{}
		s.data.Version = CurrentVersion
	}
	if len(s.data.VoxtIDs) == 0 {
		s.data.VoiceAppsBackfilled = true
	}
	for date, day := range s.data.Days {
		changed := false
		if day.ShortcutCounts == nil {
			day.ShortcutCounts = map[string]int{}
			changed = true
		}
		if day.Apps == nil {
			day.Apps = map[string]AppStats{}
			changed = true
		}
		if changed {
			s.data.Days[date] = day
		}
	}
	if s.cleanupAppBuckets() {
		s.dirty = true
		s.generation.Add(1)
	}
}

func normalizeAppName(app, fallback string) string {
	trimmed := strings.TrimSpace(app)
	if trimmed == "" || trimmed == "未知应用" || trimmed == "未命名应用" {
		return fallback
	}
	return trimmed
}

func mergeAppStats(dst, src AppStats) AppStats {
	dst.Keystrokes += src.Keystrokes
	dst.Shortcuts += src.Shortcuts
	dst.ZhChars += src.ZhChars
	dst.EnWords += src.EnWords
	dst.VoiceZh += src.VoiceZh
	dst.VoiceEnWords += src.VoiceEnWords
	dst.AudioMS += src.AudioMS
	return dst
}

func cleanupAppMap(apps map[string]AppStats) bool {
	if len(apps) == 0 {
		return false
	}
	changed := false
	for _, key := range []string{"", "未知应用", "未命名应用"} {
		stats, ok := apps[key]
		if !ok {
			continue
		}
		delete(apps, key)
		changed = true
		if !stats.HasActivity() {
			continue
		}
		target := AppSourceOther
		switch {
		case stats.Keystrokes == 0 && stats.Shortcuts == 0 && stats.VoiceZh == 0 && stats.VoiceEnWords == 0 && (stats.ZhChars > 0 || stats.EnWords > 0):
			target = AppSourceRime
		case stats.Keystrokes == 0 && stats.Shortcuts == 0 && stats.ZhChars == 0 && stats.EnWords == 0 && (stats.VoiceZh > 0 || stats.VoiceEnWords > 0 || stats.AudioMS > 0):
			target = AppSourceVoxt
		}
		apps[target] = mergeAppStats(apps[target], stats)
	}
	for key, stats := range apps {
		if !stats.HasActivity() {
			delete(apps, key)
			changed = true
		}
	}
	return changed
}

// cleanupAppBuckets reclassifies legacy unattributed keys ("未知应用", "未命名应用", "")
// into explicit source buckets without altering any totals, and prunes empty entries.
func (s *Store) cleanupAppBuckets() bool {
	changed := cleanupAppMap(s.data.Apps)
	for date, day := range s.data.Days {
		if cleanupAppMap(day.Apps) {
			s.data.Days[date] = day
			changed = true
		}
	}
	return changed
}

func (s *Store) markDirtyLocked() {
	s.dirty = true
	s.generation.Add(1)
	if s.timer == nil {
		s.timer = time.AfterFunc(2500*time.Millisecond, func() { _ = s.Flush() })
		return
	}
	s.timer.Reset(2500 * time.Millisecond)
}

// Generation returns a monotonically increasing version incremented on every store mutation.
func (s *Store) Generation() uint64 {
	return s.generation.Load()
}

func (s *Store) Save() error {
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	s.encodeBuf.Reset()
	s.mu.RLock()
	err := json.NewEncoder(&s.encodeBuf).Encode(s.data)
	path, generation := s.path, s.generation.Load()
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	if err := writeAtomic(path, s.encodeBuf.Bytes()); err != nil {
		return err
	}
	s.mu.Lock()
	if s.generation.Load() == generation {
		s.dirty = false
	}
	s.mu.Unlock()
	return nil
}
func (s *Store) Flush() error {
	s.mu.RLock()
	dirty := s.dirty
	s.mu.RUnlock()
	if !dirty {
		return nil
	}
	return s.Save()
}
func (s *Store) Close() error {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.mu.Unlock()
	return s.Flush()
}
func writeAtomic(path string, contents []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, contents, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
func dateHour(at time.Time) (string, int) { at = at.Local(); return at.Format("2006-01-02"), at.Hour() }

type legacyHour struct {
	Keyboard  int   `json:"keyboard"`
	Estimated int   `json:"estimated"`
	Voice     int   `json:"voice"`
	AudioMS   int64 `json:"audio_ms"`
	Shortcuts int   `json:"shortcuts"`
}
type legacyDay struct {
	Keyboard       int            `json:"keyboard"`
	Estimated      int            `json:"estimated"`
	Voice          int            `json:"voice"`
	AudioMS        int64          `json:"audio_ms"`
	Shortcuts      int            `json:"shortcuts"`
	Hours          [24]legacyHour `json:"hours"`
	ShortcutCounts map[string]int `json:"shortcut_counts"`
}
type legacySnapshot struct {
	Days      map[string]legacyDay                     `json:"days"`
	Shortcuts map[string]int                           `json:"shortcuts"`
	Apps      map[string]struct{ Keyboard, Voice int } `json:"apps"`
}

func migrateLegacy(legacy legacySnapshot) Snapshot {
	out := Snapshot{Version: CurrentVersion, Days: map[string]DayStats{}, Shortcuts: map[string]int{}, Apps: map[string]AppStats{}, VoxtIDs: map[string]bool{}}
	for date, old := range legacy.Days {
		d := DayStats{Keystrokes: old.Keyboard, Shortcuts: old.Shortcuts, ShortcutCounts: old.ShortcutCounts}
		for i, h := range old.Hours {
			d.Hours[i] = HourStats{Keystrokes: h.Keyboard, Shortcuts: h.Shortcuts}
		}
		out.Days[date] = d
	}
	for k, v := range legacy.Shortcuts {
		out.Shortcuts[k] = v
	}
	for k, v := range legacy.Apps {
		out.Apps[k] = AppStats{Keystrokes: v.Keyboard}
	}
	return out
}
func (s *Store) AddKeyboard(at time.Time, app string, _ int) error { return s.AddKeystroke(at, app) }
func (s *Store) AddKeystroke(at time.Time, app string) error {
	date, h := dateHour(at)
	app = normalizeAppName(app, AppSourceOther)
	s.mu.Lock()
	d := s.data.Days[date]
	if d.Apps == nil {
		d.Apps = map[string]AppStats{}
	}
	d.Keystrokes++
	d.Hours[h].Keystrokes++
	da := d.Apps[app]
	da.Keystrokes++
	d.Apps[app] = da
	s.data.Days[date] = d
	a := s.data.Apps[app]
	a.Keystrokes++
	s.data.Apps[app] = a
	s.markDirtyLocked()
	s.mu.Unlock()
	return nil
}
func (s *Store) AddShortcut(at time.Time, app, shortcut string) error {
	date, h := dateHour(at)
	app = normalizeAppName(app, AppSourceOther)
	s.mu.Lock()
	d := s.data.Days[date]
	if d.ShortcutCounts == nil {
		d.ShortcutCounts = map[string]int{}
	}
	if d.Apps == nil {
		d.Apps = map[string]AppStats{}
	}
	d.Shortcuts++
	d.Hours[h].Shortcuts++
	d.ShortcutCounts[shortcut]++
	da := d.Apps[app]
	da.Shortcuts++
	d.Apps[app] = da
	s.data.Days[date] = d
	s.data.Shortcuts[shortcut]++
	a := s.data.Apps[app]
	a.Shortcuts++
	s.data.Apps[app] = a
	s.markDirtyLocked()
	s.mu.Unlock()
	return nil
}
func (s *Store) AddRimeCommit(at time.Time, app string, zh, enWords, enChars int) error {
	date, h := dateHour(at)
	app = normalizeAppName(app, AppSourceRime)
	s.mu.Lock()
	d := s.data.Days[date]
	if d.Apps == nil {
		d.Apps = map[string]AppStats{}
	}
	d.RimeZh += zh
	d.KeyEnWords += enWords
	d.Hours[h].RimeZh += zh
	d.Hours[h].KeyEnWords += enWords
	da := d.Apps[app]
	da.ZhChars += zh
	da.EnWords += enWords
	d.Apps[app] = da
	s.data.Days[date] = d
	a := s.data.Apps[app]
	a.ZhChars += zh
	a.EnWords += enWords
	s.data.Apps[app] = a
	s.markDirtyLocked()
	s.mu.Unlock()
	return nil
}
func (s *Store) AddDirectCJK(at time.Time, app string, count int) error {
	return s.AddRimeCommit(at, app, count, 0, 0)
}
func (s *Store) AddKeyboardEnglish(at time.Time, app string, enWords int) error {
	if enWords <= 0 {
		return nil
	}
	date, h := dateHour(at)
	app = normalizeAppName(app, AppSourceOther)
	s.mu.Lock()
	d := s.data.Days[date]
	if d.Apps == nil {
		d.Apps = map[string]AppStats{}
	}
	d.KeyEnWords += enWords
	d.Hours[h].KeyEnWords += enWords
	da := d.Apps[app]
	da.EnWords += enWords
	d.Apps[app] = da
	s.data.Days[date] = d
	a := s.data.Apps[app]
	a.EnWords += enWords
	s.data.Apps[app] = a
	s.markDirtyLocked()
	s.mu.Unlock()
	return nil
}
func (s *Store) AddVoice(id string, at time.Time, app string, chars int, audioMS int64) (bool, error) {
	return s.AddVoiceCounts(id, at, app, TextCounts{ZhChars: chars}, audioMS)
}
func (s *Store) AddVoiceCounts(id string, at time.Time, app string, counts TextCounts, audioMS int64) (bool, error) {
	app = normalizeAppName(app, AppSourceVoxt)
	s.mu.Lock()
	if s.data.VoxtIDs[id] {
		s.mu.Unlock()
		return false, nil
	}
	s.data.VoxtIDs[id] = true
	date, h := dateHour(at)
	d := s.data.Days[date]
	if d.Apps == nil {
		d.Apps = map[string]AppStats{}
	}
	d.VoiceZh += counts.ZhChars
	d.VoiceEnWords += counts.EnWords
	d.AudioMS += audioMS
	d.Hours[h].VoiceZh += counts.ZhChars
	d.Hours[h].VoiceEnWords += counts.EnWords
	d.Hours[h].AudioMS += audioMS
	da := d.Apps[app]
	da.VoiceZh += counts.ZhChars
	da.VoiceEnWords += counts.EnWords
	da.AudioMS += audioMS
	d.Apps[app] = da
	s.data.Days[date] = d
	a := s.data.Apps[app]
	a.VoiceZh += counts.ZhChars
	a.VoiceEnWords += counts.EnWords
	a.AudioMS += audioMS
	s.data.Apps[app] = a
	s.markDirtyLocked()
	s.mu.Unlock()
	return true, nil
}

// NeedsVoiceAppBackfill reports whether legacy synced Voxt records have not yet
// been attributed into per-day DayStats.Apps and AppStats.AudioMS.
func (s *Store) NeedsVoiceAppBackfill() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return !s.data.VoiceAppsBackfilled && len(s.data.VoxtIDs) > 0
}

// HasVoxtID reports whether a Voxt record ID has already been counted in totals.
func (s *Store) HasVoxtID(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.VoxtIDs[id]
}

// ApplyVoiceAppBackfill populates per-day voice app attributions and per-app
// voice audio durations from previously synced Voxt rows without altering any
// day or global totals.
func (s *Store) ApplyVoiceAppBackfill(dayApps map[string]map[string]AppStats, appAudio map[string]int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.VoiceAppsBackfilled {
		return false
	}
	for date, apps := range dayApps {
		d, ok := s.data.Days[date]
		if !ok {
			continue
		}
		if d.Apps == nil {
			d.Apps = map[string]AppStats{}
		}
		for rawApp, voiceStats := range apps {
			app := normalizeAppName(rawApp, AppSourceVoxt)
			existing := d.Apps[app]
			if existing.VoiceZh == 0 && existing.VoiceEnWords == 0 && existing.AudioMS == 0 {
				existing.VoiceZh = voiceStats.VoiceZh
				existing.VoiceEnWords = voiceStats.VoiceEnWords
				existing.AudioMS = voiceStats.AudioMS
				d.Apps[app] = existing
			}
		}
		s.data.Days[date] = d
	}
	for rawApp, ms := range appAudio {
		if ms <= 0 {
			continue
		}
		app := normalizeAppName(rawApp, AppSourceVoxt)
		existing, ok := s.data.Apps[app]
		if ok && existing.AudioMS == 0 {
			existing.AudioMS = ms
			s.data.Apps[app] = existing
		}
	}
	s.data.VoiceAppsBackfilled = true
	s.markDirtyLocked()
	return true
}

func cloneDayStats(day DayStats) DayStats {
	copyDay := day
	if len(day.ShortcutCounts) > 0 {
		copyDay.ShortcutCounts = make(map[string]int, len(day.ShortcutCounts))
		for k, v := range day.ShortcutCounts {
			copyDay.ShortcutCounts[k] = v
		}
	} else {
		copyDay.ShortcutCounts = nil
	}
	if len(day.Apps) > 0 {
		copyDay.Apps = make(map[string]AppStats, len(day.Apps))
		for k, v := range day.Apps {
			copyDay.Apps[k] = v
		}
	} else {
		copyDay.Apps = nil
	}
	return copyDay
}

func cloneSnapshot(source Snapshot) Snapshot {
	target := Snapshot{
		Version:             source.Version,
		Days:                make(map[string]DayStats, len(source.Days)),
		Shortcuts:           make(map[string]int, len(source.Shortcuts)),
		Apps:                make(map[string]AppStats, len(source.Apps)),
		VoxtIDs:             make(map[string]bool, len(source.VoxtIDs)),
		VoiceAppsBackfilled: source.VoiceAppsBackfilled,
	}
	for date, day := range source.Days {
		target.Days[date] = cloneDayStats(day)
	}
	for k, v := range source.Shortcuts {
		target.Shortcuts[k] = v
	}
	for k, v := range source.Apps {
		target.Apps[k] = v
	}
	for k, v := range source.VoxtIDs {
		target.VoxtIDs[k] = v
	}
	return target
}

// ViewSnapshot returns a lightweight snapshot for dashboard rendering, preserving
// per-day apps and per-day shortcut maps while omitting internal Voxt dedup IDs.
func (s *Store) ViewSnapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	src := s.data
	target := Snapshot{
		Version:             src.Version,
		Days:                make(map[string]DayStats, len(src.Days)),
		Shortcuts:           make(map[string]int, len(src.Shortcuts)),
		Apps:                make(map[string]AppStats, len(src.Apps)),
		VoiceAppsBackfilled: src.VoiceAppsBackfilled,
	}
	for date, day := range src.Days {
		target.Days[date] = cloneDayStats(day)
	}
	for k, v := range src.Shortcuts {
		target.Shortcuts[k] = v
	}
	for k, v := range src.Apps {
		target.Apps[k] = v
	}
	return target
}

// DaySummary is the small, allocation-free view of one day used by the
// menu bar hot path.
type DaySummary struct {
	OutputTotal  int
	ZhTotal      int
	EnWordsTotal int
	Keystrokes   int
	Shortcuts    int
	AudioMS      int64
}

// TodaySummary reads one day's integer totals under RLock without cloning the
// snapshot maps.
func (s *Store) TodaySummary(date string) DaySummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	day := s.data.Days[date]
	zh := day.RimeZh + day.VoiceZh
	en := day.KeyEnWords + day.VoiceEnWords
	return DaySummary{
		OutputTotal:  zh + en,
		ZhTotal:      zh,
		EnWordsTotal: en,
		Keystrokes:   day.Keystrokes,
		Shortcuts:    day.Shortcuts,
		AudioMS:      day.AudioMS,
	}
}

func fillDateKey(buf *[10]byte, year int, month time.Month, day int) {
	buf[0] = byte('0' + (year/1000)%10)
	buf[1] = byte('0' + (year/100)%10)
	buf[2] = byte('0' + (year/10)%10)
	buf[3] = byte('0' + year%10)
	buf[4] = '-'
	m := int(month)
	buf[5] = byte('0' + m/10)
	buf[6] = byte('0' + m%10)
	buf[7] = '-'
	buf[8] = byte('0' + day/10)
	buf[9] = byte('0' + day%10)
}

func (s *Store) Snapshot() Snapshot { s.mu.RLock(); defer s.mu.RUnlock(); return cloneSnapshot(s.data) }
func (s *Store) Dates() []string {
	s.mu.RLock()
	out := make([]string, 0, len(s.data.Days))
	for d := range s.data.Days {
		out = append(out, d)
	}
	s.mu.RUnlock()
	sort.Strings(out)
	return out
}
func dayActive(d DayStats) bool { return d.Keystrokes > 0 || d.Shortcuts > 0 || d.OutputTotal() > 0 }
func (s *Store) Streak(now time.Time) int {
	day := now.Local()
	var buf [10]byte
	s.mu.RLock()
	defer s.mu.RUnlock()
	y, m, d := day.Date()
	fillDateKey(&buf, y, m, d)
	if !dayActive(s.data.Days[string(buf[:])]) {
		day = day.AddDate(0, 0, -1)
	}
	n := 0
	for {
		y, m, d = day.Date()
		fillDateKey(&buf, y, m, d)
		if !dayActive(s.data.Days[string(buf[:])]) {
			break
		}
		n++
		day = day.AddDate(0, 0, -1)
	}
	return n
}
func (s *Store) MostUsedShortcut(date string) (string, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := s.data.Days[date]
	best := ""
	n := 0
	for k, v := range d.ShortcutCounts {
		if v > n || (v == n && k < best) {
			best, n = k, v
		}
	}
	return best, n
}
func (s *Store) DayComparison(date string) (DayStats, DayStats) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	today := s.data.Days[date]
	today.ShortcutCounts = nil
	today.Apps = nil
	at, e := time.ParseInLocation("2006-01-02", date, time.Local)
	if e != nil {
		return today, DayStats{}
	}
	prev := at.AddDate(0, 0, -1)
	var buf [10]byte
	y, m, d := prev.Date()
	fillDateKey(&buf, y, m, d)
	yesterday := s.data.Days[string(buf[:])]
	yesterday.ShortcutCounts = nil
	yesterday.Apps = nil
	return today, yesterday
}
func (s *Store) Path() string { return s.path }
