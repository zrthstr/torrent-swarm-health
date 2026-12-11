package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zrthstr/torrent-swarm-health/internal/config"
	"github.com/zrthstr/torrent-swarm-health/internal/store"
)

func TestSelectForScrape(t *testing.T) {
	ts := []store.Torrent{
		{InfoHash: "a", Collection: "comics"},
		{InfoHash: "b", Collection: "scimag"},
		{InfoHash: "c", Collection: "scimag"},
		{InfoHash: "d", Collection: "fiction"},
	}
	if got := selectForScrape(ts, config.ScrapeConfig{}); len(got) != 4 {
		t.Fatalf("no filter = %d, want 4", len(got))
	}
	if got := selectForScrape(ts, config.ScrapeConfig{Collections: []string{"scimag"}}); len(got) != 2 {
		t.Fatalf("scimag = %d, want 2", len(got))
	}
	if got := selectForScrape(ts, config.ScrapeConfig{Limit: 1}); len(got) != 1 {
		t.Fatalf("limit = %d, want 1", len(got))
	}
	if got := selectForScrape(ts, config.ScrapeConfig{Collections: []string{"scimag"}, Limit: 1}); len(got) != 1 {
		t.Fatalf("scimag+limit = %d, want 1", len(got))
	}
	if got := selectForScrape(ts, config.ScrapeConfig{Collections: []string{"nope"}}); len(got) != 0 {
		t.Fatalf("unknown collection = %d, want 0", len(got))
	}
}

func TestMirrorLocaldirParams(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []string{"comics", "scimag"} {
		if err := os.MkdirAll(filepath.Join(dir, c), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	type coll struct {
		Dir       string `json:"dir"`
		Recursive bool   `json:"recursive"`
	}
	var parsed struct {
		Collections map[string]coll `json:"collections"`
	}

	raw, err := mirrorLocaldirParams(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Collections) != 2 {
		t.Fatalf("collections = %d, want 2", len(parsed.Collections))
	}
	if parsed.Collections["comics"].Dir != filepath.Join(dir, "comics") {
		t.Errorf("comics dir = %q", parsed.Collections["comics"].Dir)
	}

	empty := t.TempDir()
	raw2, err := mirrorLocaldirParams(empty)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Collections = nil
	if err := json.Unmarshal(raw2, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Collections) != 1 {
		t.Fatalf("empty-dir fallback collections = %d, want 1", len(parsed.Collections))
	}
	if _, err := mirrorLocaldirParams(filepath.Join(dir, "does-not-exist")); err == nil {
		t.Error("missing dir should error")
	}
}

func TestRunDaemonStopsOnCancelledContext(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		Health: config.HealthConfig{Concurrency: 4, TrackerConcurrency: 4, TrackerTimeoutSec: 1, DHTTimeoutSec: 1},
		Store:  config.StoreConfig{Type: "json", Path: filepath.Join(dir, "state.json")},
		Output: config.OutputConfig{JSON: filepath.Join(dir, "out.json")},
		Daemon: config.DaemonConfig{IntervalSec: 3600},
	}
	st, err := store.OpenJSON(cfg.Store.Path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan error, 1)
	go func() { done <- runDaemon(ctx, cfg, st) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runDaemon returned %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("runDaemon did not return on cancelled context")
	}

	if _, err := os.Stat(cfg.Output.JSON); !os.IsNotExist(err) {
		t.Errorf("output written during shutdown (stat err=%v)", err)
	}
}
