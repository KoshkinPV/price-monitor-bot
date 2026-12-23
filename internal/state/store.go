package state

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Entry stores the last observed snapshot for a monitored target.
type Entry struct {
	Price     string    `json:"price,omitempty"`
	Available bool      `json:"available"`
	Status    int       `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
}

// HistoryEvent records a single initial observation or detected change.
type HistoryEvent struct {
	Key           string    `json:"key"`
	Name          string    `json:"name,omitempty"`
	PrevPrice     string    `json:"prev_price,omitempty"`
	Price         string    `json:"price,omitempty"`
	PrevAvailable *bool     `json:"prev_available,omitempty"`
	Available     bool      `json:"available"`
	Status        int       `json:"status"`
	EventType     string    `json:"event_type"` // "initial", "changed"
	RecordedAt    time.Time `json:"recorded_at"`
}

// Store persists target snapshots in a JSON file with atomic writes
// and optionally appends change history to a JSONL file.
type Store struct {
	path        string
	historyPath string
	mu          sync.Mutex
	data        map[string]Entry
}

func NewStore(path string) (*Store, error) {
	return NewStoreWithHistory(path, "")
}

func NewStoreWithHistory(path, historyPath string) (*Store, error) {
	s := &Store{
		path:        path,
		historyPath: historyPath,
		data:        make(map[string]Entry),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, &s.data)
}

func (s *Store) Get(key string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.data[key]
	return e, ok
}

// SetAndCheckChanged updates the entry and reports whether price or availability changed.
// When a change is detected and historyPath is configured, an event is appended to the JSONL log.
func (s *Store) SetAndCheckChanged(key string, next Entry) (prev Entry, existed bool, changed bool, err error) {
	return s.SetAndCheckChangedNamed(key, "", next)
}

// SetAndCheckChangedNamed is like SetAndCheckChanged and records target name in history.
func (s *Store) SetAndCheckChangedNamed(key, name string, next Entry) (prev Entry, existed bool, changed bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	prev, existed = s.data[key]
	changed = !existed || prev.Price != next.Price || prev.Available != next.Available
	if !changed {
		return prev, existed, false, nil
	}

	s.data[key] = next
	if err := s.saveLocked(); err != nil {
		return prev, existed, false, err
	}

	if s.historyPath != "" {
		event := HistoryEvent{
			Key:        key,
			Name:       name,
			Price:      next.Price,
			Available:  next.Available,
			Status:     next.Status,
			EventType:  "initial",
			RecordedAt: next.UpdatedAt,
		}
		if existed {
			event.EventType = "changed"
			event.PrevPrice = prev.Price
			prevAvail := prev.Available
			event.PrevAvailable = &prevAvail
		}
		if err := s.appendHistoryLocked(event); err != nil {
			return prev, existed, true, err
		}
	}

	return prev, existed, true, nil
}

// ReadHistory returns up to limit most recent events (0 = all).
func (s *Store) ReadHistory(limit int) ([]HistoryEvent, error) {
	if s.historyPath == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := os.Open(s.historyPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var events []HistoryEvent
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev HistoryEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if limit > 0 && len(events) > limit {
		events = events[len(events)-limit:]
	}
	return events, nil
}

func (s *Store) saveLocked() error {
	dir := filepath.Dir(s.path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) appendHistoryLocked(ev HistoryEvent) error {
	dir := filepath.Dir(s.historyPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(s.historyPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	raw, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	_, err = f.Write(raw)
	return err
}
