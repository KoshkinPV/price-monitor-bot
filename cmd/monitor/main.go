package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/KoshkinPV/price-monitor-bot/internal/checker"
	"github.com/KoshkinPV/price-monitor-bot/internal/notify"
	"github.com/KoshkinPV/price-monitor-bot/internal/state"
)

type Config struct {
	IntervalSeconds       int              `json:"interval_seconds"`
	Workers               int              `json:"workers"`
	RequestTimeoutSeconds int              `json:"request_timeout_seconds"`
	StateFile             string           `json:"state_file"`
	HistoryFile           string           `json:"history_file"`
	Targets               []checker.Target `json:"targets"`
}

func loadConfig(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, err
	}
	if cfg.IntervalSeconds <= 0 {
		cfg.IntervalSeconds = 60
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.RequestTimeoutSeconds <= 0 {
		cfg.RequestTimeoutSeconds = 10
	}
	if cfg.StateFile == "" {
		cfg.StateFile = "state.json"
	}
	if cfg.HistoryFile == "" {
		cfg.HistoryFile = "history.jsonl"
	}
	return cfg, nil
}

func main() {
	configPath := flag.String("config", "config.example.json", "path to JSON config file")
	once := flag.Bool("once", false, "run a single check cycle and exit")
	flag.Parse()

	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	store, err := state.NewStoreWithHistory(cfg.StateFile, cfg.HistoryFile)
	if err != nil {
		log.Fatalf("open state store: %v", err)
	}

	notifier := notify.NewTelegramClient(
		os.Getenv("TELEGRAM_BOT_TOKEN"),
		os.Getenv("TELEGRAM_CHAT_ID"),
	)
	chk := checker.New(time.Duration(cfg.RequestTimeoutSeconds)*time.Second, cfg.Workers)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	runCycle := func() {
		results := chk.CheckAll(ctx, cfg.Targets)
		for _, res := range results {
			if res.Err != nil {
				log.Printf("check failed for %s (%s): %v", res.Target.Name, res.Target.URL, res.Err)
				continue
			}

			next := state.Entry{
				Price:     res.Price,
				Available: res.Available,
				Status:    res.StatusCode,
				UpdatedAt: res.CheckedAt,
			}
			prev, existed, changed, err := store.SetAndCheckChangedNamed(res.Target.URL, res.Target.Name, next)
			if err != nil {
				log.Printf("save state for %s: %v", res.Target.Name, err)
				continue
			}
			if !changed {
				continue
			}

			msg := formatAlert(res, prev, existed)
			if err := notifier.Send(ctx, msg); err != nil {
				log.Printf("send alert for %s: %v", res.Target.Name, err)
			}
		}
	}

	log.Printf("monitoring %d target(s) with %d worker(s), interval=%ds", len(cfg.Targets), cfg.Workers, cfg.IntervalSeconds)
	runCycle()
	if *once {
		return
	}

	ticker := time.NewTicker(time.Duration(cfg.IntervalSeconds) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("shutting down gracefully")
			return
		case <-ticker.C:
			runCycle()
		}
	}
}

func formatAlert(res checker.Result, prev state.Entry, existed bool) string {
	statusLabel := "ДОСТУПЕН"
	if !res.Available {
		statusLabel = "НЕДОСТУПЕН"
	}
	if !existed {
		priceText := res.Price
		if priceText == "" {
			priceText = "не найдена"
		}
		return fmt.Sprintf(
			"Старт мониторинга: %s\nСтатус: %s (HTTP %d)\nЦена: %s\nURL: %s",
			res.Target.Name, statusLabel, res.StatusCode, priceText, res.Target.URL,
		)
	}
	return fmt.Sprintf(
		"Изменение: %s\nСтатус: %s (было available=%t, HTTP %d)\nЦена: %q → %q\nURL: %s",
		res.Target.Name, statusLabel, prev.Available, res.StatusCode, prev.Price, res.Price, res.Target.URL,
	)
}
