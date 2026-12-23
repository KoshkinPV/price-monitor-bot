package state

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStoreDeduplicationAndHistory(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	historyPath := filepath.Join(dir, "history.jsonl")

	store, err := NewStoreWithHistory(statePath, historyPath)
	if err != nil {
		t.Fatalf("NewStoreWithHistory: %v", err)
	}

	now := time.Date(2026, 12, 23, 6, 0, 0, 0, time.UTC)
	url := "https://example.com/item"

	// 1. First observation -> changed=true, existed=false
	_, existed, changed, err := store.SetAndCheckChangedNamed(url, "Item", Entry{
		Price: "99.90", Available: true, Status: 200, UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("first set: %v", err)
	}
	if existed || !changed {
		t.Fatalf("expected existed=false changed=true, got existed=%t changed=%t", existed, changed)
	}

	// 2. Identical observation -> deduplicated (changed=false)
	_, existed, changed, err = store.SetAndCheckChangedNamed(url, "Item", Entry{
		Price: "99.90", Available: true, Status: 200, UpdatedAt: now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("second set: %v", err)
	}
	if !existed || changed {
		t.Fatalf("expected existed=true changed=false, got existed=%t changed=%t", existed, changed)
	}

	// 3. Price drop -> changed=true
	prev, existed, changed, err := store.SetAndCheckChangedNamed(url, "Item", Entry{
		Price: "79.90", Available: true, Status: 200, UpdatedAt: now.Add(2 * time.Minute),
	})
	if err != nil {
		t.Fatalf("third set: %v", err)
	}
	if !existed || !changed || prev.Price != "99.90" {
		t.Fatalf("unexpected result: prev=%+v existed=%t changed=%t", prev, existed, changed)
	}

	// 4. Reload from disk and verify persistence
	reloaded, err := NewStoreWithHistory(statePath, historyPath)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	got, ok := reloaded.Get(url)
	if !ok || got.Price != "79.90" {
		t.Fatalf("expected persisted price 79.90, got ok=%t entry=%+v", ok, got)
	}

	history, err := reloaded.ReadHistory(0)
	if err != nil {
		t.Fatalf("ReadHistory: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("expected 2 history events, got %d", len(history))
	}
	if history[0].EventType != "initial" || history[1].EventType != "changed" {
		t.Fatalf("unexpected history event types: %+v", history)
	}
	if history[1].PrevPrice != "99.90" || history[1].Price != "79.90" {
		t.Fatalf("unexpected price transition in history: %+v", history[1])
	}
}
