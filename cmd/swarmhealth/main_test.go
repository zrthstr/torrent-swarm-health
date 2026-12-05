package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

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
