package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStores(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		s, err := OpenJSON(filepath.Join(t.TempDir(), "state.json"))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		runStoreContract(t, s)
	})
	t.Run("sqlite", func(t *testing.T) {
		s, err := OpenSQLite(filepath.Join(t.TempDir(), "state.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		runStoreContract(t, s)
	})
}

func runStoreContract(t *testing.T, s Store) {
	t.Helper()

	if err := s.UpsertTorrent(Torrent{
		InfoHash: "aa", Collection: "c", FileName: "f", URL: "u",
		SizeBytes: 10, Trackers: []string{"x", "y"},
	}); err != nil {
		t.Fatal(err)
	}

	if err := s.ApplyHealth("missing", Health{At: time.Now()}); err == nil {
		t.Error("ApplyHealth on unknown infohash should error")
	}

	now := time.Now().UTC().Truncate(time.Second)
	if err := s.ApplyHealth("aa", Health{Seeders: 5, Leechers: 2, Completed: 3, DHTPeers: 7, At: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyHealth("aa", Health{Seeders: 1, Leechers: 9, Completed: 0, DHTPeers: 4, At: now}); err != nil {
		t.Fatal(err)
	}

	if err := s.UpsertTorrent(Torrent{
		InfoHash: "aa", Collection: "c2", FileName: "f2", URL: "u", SizeBytes: 20,
	}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("len=%d, want 1", len(list))
	}
	g := list[0]
	if g.Seeders != 5 {
		t.Errorf("seeders=%d, want max 5", g.Seeders)
	}
	if g.Leechers != 9 {
		t.Errorf("leechers=%d, want max 9", g.Leechers)
	}
	if g.Completed != 3 {
		t.Errorf("completed=%d, want max 3", g.Completed)
	}
	if g.DHTPeers != 7 {
		t.Errorf("dht=%d, want max 7", g.DHTPeers)
	}
	if g.ScrapeSuccessCount != 2 {
		t.Errorf("scrape_success_count=%d, want 2", g.ScrapeSuccessCount)
	}
	if g.Collection != "c2" || g.SizeBytes != 20 {
		t.Errorf("metadata not updated by upsert: %+v", g)
	}
	if len(g.Trackers) != 0 && (len(g.Trackers) != 2) {
		t.Errorf("trackers roundtrip unexpected: %v", g.Trackers)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}

	if h, ok := s.(Historian); ok {
		hist, err := h.History("aa", 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(hist) != 2 {
			t.Fatalf("history len = %d, want 2", len(hist))
		}
		if hist[0].Seeders != 5 || hist[1].Seeders != 1 {
			t.Errorf("history order/values wrong: %+v", hist)
		}
	}
}
