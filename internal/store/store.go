package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	CurrentVersion = 2

	AppSourceRime  = "Rime 输入"
	AppSourceVoxt  = "Voxt 语音"
	AppSourceOther = "其他应用"
)

type DayStats struct {
	Keystrokes     int            `json:"keystrokes"`
	Shortcuts      int            `json:"shortcuts"`
	RimeZh         int            `json:"rime_zh"`
	KeyEnWords     int            `json:"key_en_words"`
	VoiceZh        int            `json:"voice_zh"`
	VoiceEnWords   int            `json:"voice_en_words"`
	AudioMS        int64          `json:"audio_ms"`
	Hours          [24]HourStats  `json:"hours"`
	ShortcutCounts map[string]int `json:"shortcut_counts,omitempty"`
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
	Keystrokes   int `json:"keystrokes"`
	ZhChars      int `json:"zh_chars"`
	EnWords      int `json:"en_words"`
	VoiceZh      int `json:"voice_zh"`
	VoiceEnWords int `json:"voice_en_words"`
}

func (a AppStats) OutputTotal() int { return a.ZhChars + a.EnWords + a.VoiceZh + a.VoiceEnWords }

type Snapshot struct {
	Version   int                 `json:"version"`
	Days      map[string]DayStats `json:"days"`
	Shortcuts map[string]int      `json:"shortcuts"`
	Apps      map[string]AppStats `json:"apps"`
	VoxtIDs   map[string]bool     `json:"voxt_ids"`
}

type Store struct {
	mu         sync.RWMutex
	persistMu  sync.Mutex
	path       string
	data       Snapshot
	dirty      bool
	generation uint64
	timer      *time.Timer
}

func New(path string) (*Store, error) {
	if path == "" {
		path = DefaultPath()
	}
	s := &Store{path: path, data: Snapshot{Version: CurrentVersion, Days: map[string]DayStats{}, Shortcuts: map[string]int{}, Apps: map[string]AppStats{}, VoxtIDs: map[string]bool{}}}
	contents, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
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
	for date, day := range s.data.Days {
		if day.ShortcutCounts == nil {
			day.ShortcutCounts = map[string]int{}
			s.data.Days[date] = day
		}
	}
	if s.cleanupAppBuckets() {
		s.dirty = true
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
	dst.ZhChars += src.ZhChars
	dst.EnWords += src.EnWords
	dst.VoiceZh += src.VoiceZh
	dst.VoiceEnWords += src.VoiceEnWords
	return dst
}

// cleanupAppBuckets reclassifies legacy unattributed keys ("未知应用", "未命名应用", "")
// into explicit source buckets without altering any totals, and prunes empty entries.
func (s *Store) cleanupAppBuckets() bool {
	changed := false
	for _, key := range []string{"", "未知应用", "未命名应用"} {
		stats, ok := s.data.Apps[key]
		if !ok {
			continue
		}
		delete(s.data.Apps, key)
		changed = true
		if stats.Keystrokes == 0 && stats.OutputTotal() == 0 {
			continue
		}
		target := AppSourceOther
		switch {
		case stats.Keystrokes == 0 && stats.VoiceZh == 0 && stats.VoiceEnWords == 0 && (stats.ZhChars > 0 || stats.EnWords > 0):
			target = AppSourceRime
		case stats.Keystrokes == 0 && stats.ZhChars == 0 && stats.EnWords == 0 && (stats.VoiceZh > 0 || stats.VoiceEnWords > 0):
			target = AppSourceVoxt
		}
		s.data.Apps[target] = mergeAppStats(s.data.Apps[target], stats)
	}
	for key, stats := range s.data.Apps {
		if stats.Keystrokes == 0 && stats.OutputTotal() == 0 {
			delete(s.data.Apps, key)
			changed = true
		}
	}
	return changed
}

func (s *Store) markDirtyLocked() {
	s.dirty = true
	s.generation++
	if s.timer == nil {
		s.timer = time.AfterFunc(2500*time.Millisecond, func() { _ = s.Flush() })
		return
	}
	s.timer.Reset(2500 * time.Millisecond)
}
func (s *Store) Save() error {
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	s.mu.RLock()
	contents, err := json.MarshalIndent(s.data, "", "  ")
	path, generation := s.path, s.generation
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	if err := writeAtomic(path, contents); err != nil {
		return err
	}
	s.mu.Lock()
	if s.generation == generation {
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
	d.Keystrokes++
	d.Hours[h].Keystrokes++
	s.data.Days[date] = d
	a := s.data.Apps[app]
	a.Keystrokes++
	s.data.Apps[app] = a
	s.markDirtyLocked()
	s.mu.Unlock()
	return nil
}
func (s *Store) AddShortcut(at time.Time, app, shortcut string) error {
	_ = app
	date, h := dateHour(at)
	s.mu.Lock()
	d := s.data.Days[date]
	if d.ShortcutCounts == nil {
		d.ShortcutCounts = map[string]int{}
	}
	d.Shortcuts++
	d.Hours[h].Shortcuts++
	d.ShortcutCounts[shortcut]++
	s.data.Days[date] = d
	s.data.Shortcuts[shortcut]++
	s.markDirtyLocked()
	s.mu.Unlock()
	return nil
}
func (s *Store) AddRimeCommit(at time.Time, app string, zh, enWords, enChars int) error {
	date, h := dateHour(at)
	app = normalizeAppName(app, AppSourceRime)
	s.mu.Lock()
	d := s.data.Days[date]
	d.RimeZh += zh
	d.KeyEnWords += enWords
	d.Hours[h].RimeZh += zh
	d.Hours[h].KeyEnWords += enWords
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
	d.VoiceZh += counts.ZhChars
	d.VoiceEnWords += counts.EnWords
	d.AudioMS += audioMS
	d.Hours[h].VoiceZh += counts.ZhChars
	d.Hours[h].VoiceEnWords += counts.EnWords
	d.Hours[h].AudioMS += audioMS
	s.data.Days[date] = d
	a := s.data.Apps[app]
	a.VoiceZh += counts.ZhChars
	a.VoiceEnWords += counts.EnWords
	s.data.Apps[app] = a
	s.markDirtyLocked()
	s.mu.Unlock()
	return true, nil
}

func cloneSnapshot(source Snapshot) Snapshot {
	target := Snapshot{Version: source.Version, Days: map[string]DayStats{}, Shortcuts: map[string]int{}, Apps: map[string]AppStats{}, VoxtIDs: map[string]bool{}}
	for date, day := range source.Days {
		copyDay := day
		copyDay.ShortcutCounts = map[string]int{}
		for k, v := range day.ShortcutCounts {
			copyDay.ShortcutCounts[k] = v
		}
		target.Days[date] = copyDay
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

// DaySummary is the small, allocation-free view of one day used by the
// menu bar hot path.
type DaySummary struct {
	OutputTotal  int
	ZhTotal      int
	EnWordsTotal int
	Keystrokes   int
	Shortcuts    int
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
	}
}

func (s *Store) Snapshot() Snapshot { s.mu.RLock(); defer s.mu.RUnlock(); return cloneSnapshot(s.data) }
func (s *Store) Dates() []string {
	snap := s.Snapshot()
	out := make([]string, 0, len(snap.Days))
	for d := range snap.Days {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}
func dayActive(d DayStats) bool { return d.Keystrokes > 0 || d.Shortcuts > 0 || d.OutputTotal() > 0 }
func (s *Store) Streak(now time.Time) int {
	snap := s.Snapshot()
	day := now.Local()
	if !dayActive(snap.Days[day.Format("2006-01-02")]) {
		day = day.AddDate(0, 0, -1)
	}
	n := 0
	for dayActive(snap.Days[day.Format("2006-01-02")]) {
		n++
		day = day.AddDate(0, 0, -1)
	}
	return n
}
func (s *Store) MostUsedShortcut(date string) (string, int) {
	d := s.Snapshot().Days[date]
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
	snap := s.Snapshot()
	at, e := time.ParseInLocation("2006-01-02", date, time.Local)
	if e != nil {
		return snap.Days[date], DayStats{}
	}
	return snap.Days[date], snap.Days[at.AddDate(0, 0, -1).Format("2006-01-02")]
}
func (s *Store) Path() string { return s.path }
