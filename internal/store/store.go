package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
	"unicode"
)

// DayStats stores aggregate counts only. Raw keyboard and transcript content never enters it.
type DayStats struct {
	Keyboard       int            `json:"keyboard"`
	Estimated      int            `json:"estimated"`
	Voice          int            `json:"voice"`
	AudioMS        int64          `json:"audio_ms"`
	Shortcuts      int            `json:"shortcuts"`
	Hours          [24]HourStats  `json:"hours"`
	ShortcutCounts map[string]int `json:"shortcut_counts,omitempty"`
}

type HourStats struct {
	Keyboard  int `json:"keyboard"`
	Estimated int `json:"estimated"`
	Voice     int `json:"voice"`
	Shortcuts int `json:"shortcuts"`
}

type AppStats struct {
	Keyboard int `json:"keyboard"`
	Voice    int `json:"voice"`
}

type Snapshot struct {
	Days      map[string]DayStats `json:"days"`
	Shortcuts map[string]int      `json:"shortcuts"`
	Apps      map[string]AppStats `json:"apps"`
	VoxtIDs   map[string]bool     `json:"voxt_ids"`
}

// Store is an in-memory aggregate with atomic, debounced JSON persistence.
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
	store := &Store{
		path: path,
		data: Snapshot{
			Days:      make(map[string]DayStats),
			Shortcuts: make(map[string]int),
			Apps:      make(map[string]AppStats),
			VoxtIDs:   make(map[string]bool),
		},
	}
	contents, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(contents, &store.data); err != nil {
		return nil, err
	}
	store.ensureMaps()
	return store, nil
}

func DefaultPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "KeyPulse", "stats.json")
}

func (s *Store) ensureMaps() {
	if s.data.Days == nil {
		s.data.Days = make(map[string]DayStats)
	}
	if s.data.Shortcuts == nil {
		s.data.Shortcuts = make(map[string]int)
	}
	if s.data.Apps == nil {
		s.data.Apps = make(map[string]AppStats)
	}
	if s.data.VoxtIDs == nil {
		s.data.VoxtIDs = make(map[string]bool)
	}
	for date, day := range s.data.Days {
		if day.ShortcutCounts == nil {
			day.ShortcutCounts = make(map[string]int)
			s.data.Days[date] = day
		}
	}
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

// Save explicitly persists the current aggregate, even when it is not dirty.
func (s *Store) Save() error {
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	s.mu.RLock()
	contents, err := json.MarshalIndent(s.data, "", "  ")
	path := s.path
	generation := s.generation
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

// Flush writes only when the aggregate changed since the previous flush.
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
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, contents, 0600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

func dateHour(at time.Time) (string, int) {
	at = at.Local()
	return at.Format("2006-01-02"), at.Hour()
}

func (s *Store) AddKeyboard(at time.Time, app string, estimated int) error {
	date, hour := dateHour(at)
	s.mu.Lock()
	day := s.data.Days[date]
	day.Keyboard++
	day.Estimated += estimated
	day.Hours[hour].Keyboard++
	day.Hours[hour].Estimated += estimated
	s.data.Days[date] = day
	application := s.data.Apps[app]
	application.Keyboard++
	s.data.Apps[app] = application
	s.markDirtyLocked()
	s.mu.Unlock()
	return nil
}

func (s *Store) AddShortcut(at time.Time, app, shortcut string) error {
	date, hour := dateHour(at)
	s.mu.Lock()
	day := s.data.Days[date]
	if day.ShortcutCounts == nil {
		day.ShortcutCounts = make(map[string]int)
	}
	day.Shortcuts++
	day.Hours[hour].Shortcuts++
	day.ShortcutCounts[shortcut]++
	s.data.Days[date] = day
	s.data.Shortcuts[shortcut]++
	if app != "" {
		s.data.Apps[app] = s.data.Apps[app]
	}
	s.markDirtyLocked()
	s.mu.Unlock()
	return nil
}

func (s *Store) AddVoice(id string, at time.Time, app string, chars int, audioMS int64) (bool, error) {
	s.mu.Lock()
	if s.data.VoxtIDs[id] {
		s.mu.Unlock()
		return false, nil
	}
	s.data.VoxtIDs[id] = true
	date, hour := dateHour(at)
	day := s.data.Days[date]
	day.Voice += chars
	day.AudioMS += audioMS
	day.Hours[hour].Voice += chars
	s.data.Days[date] = day
	application := s.data.Apps[app]
	application.Voice += chars
	s.data.Apps[app] = application
	s.markDirtyLocked()
	s.mu.Unlock()
	return true, nil
}

func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneSnapshot(s.data)
}

func cloneSnapshot(source Snapshot) Snapshot {
	target := Snapshot{
		Days:      make(map[string]DayStats, len(source.Days)),
		Shortcuts: make(map[string]int, len(source.Shortcuts)),
		Apps:      make(map[string]AppStats, len(source.Apps)),
		VoxtIDs:   make(map[string]bool, len(source.VoxtIDs)),
	}
	for date, day := range source.Days {
		copyDay := day
		copyDay.ShortcutCounts = make(map[string]int, len(day.ShortcutCounts))
		for shortcut, count := range day.ShortcutCounts {
			copyDay.ShortcutCounts[shortcut] = count
		}
		target.Days[date] = copyDay
	}
	for shortcut, count := range source.Shortcuts {
		target.Shortcuts[shortcut] = count
	}
	for app, stats := range source.Apps {
		target.Apps[app] = stats
	}
	for id, seen := range source.VoxtIDs {
		target.VoxtIDs[id] = seen
	}
	return target
}

func (s *Store) Dates() []string {
	snapshot := s.Snapshot()
	dates := make([]string, 0, len(snapshot.Days))
	for date := range snapshot.Days {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	return dates
}

func dayActive(day DayStats) bool {
	return day.Keyboard > 0 || day.Estimated > 0 || day.Voice > 0 || day.Shortcuts > 0
}

// Streak starts at yesterday when today has no activity.
func (s *Store) Streak(now time.Time) int {
	snapshot := s.Snapshot()
	day := now.Local()
	if !dayActive(snapshot.Days[day.Format("2006-01-02")]) {
		day = day.AddDate(0, 0, -1)
	}
	streak := 0
	for dayActive(snapshot.Days[day.Format("2006-01-02")]) {
		streak++
		day = day.AddDate(0, 0, -1)
	}
	return streak
}

func (s *Store) MostUsedShortcut(date string) (string, int) {
	day := s.Snapshot().Days[date]
	best := ""
	count := 0
	for shortcut, value := range day.ShortcutCounts {
		if value > count || (value == count && shortcut < best) {
			best, count = shortcut, value
		}
	}
	return best, count
}

func (s *Store) DayComparison(date string) (DayStats, DayStats) {
	snapshot := s.Snapshot()
	at, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return snapshot.Days[date], DayStats{}
	}
	return snapshot.Days[date], snapshot.Days[at.AddDate(0, 0, -1).Format("2006-01-02")]
}

func UnicodeCount(text string) int {
	count := 0
	for _, r := range text {
		if !unicode.IsSpace(r) {
			count++
		}
	}
	return count
}

func (s *Store) Path() string { return s.path }
