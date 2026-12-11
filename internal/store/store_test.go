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

func TestApplyHealthBatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func(string) (Store, error)
	}{
		{"json", func(p string) (Store, error) { return OpenJSON(p) }},
		{"sqlite", func(p string) (Store, error) { return OpenSQLite(p) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := tc.open(filepath.Join(t.TempDir(), "state"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			for _, ih := range []string{"aa", "bb"} {
				if err := s.UpsertTorrent(Torrent{InfoHash: ih, Collection: "c", FileName: ih}); err != nil {
					t.Fatal(err)
				}
			}
			now := time.Now().UTC().Truncate(time.Second)
			n, err := s.ApplyHealthBatch(map[string]Health{
				"aa":      {Seeders: 5, Leechers: 2, At: now},
				"bb":      {Seeders: 1, At: now},
				"unknown": {Seeders: 9, At: now},
			})
			if err != nil {
				t.Fatal(err)
			}
			if n != 2 {
				t.Fatalf("applied=%d, want 2 (unknown skipped)", n)
			}
			if _, err := s.ApplyHealthBatch(map[string]Health{"aa": {Seeders: 3, Leechers: 8, At: now}}); err != nil {
				t.Fatal(err)
			}
			list, err := s.List()
			if err != nil {
				t.Fatal(err)
			}
			byIH := map[string]Torrent{}
			for _, g := range list {
				byIH[g.InfoHash] = g
			}
			if g := byIH["aa"]; g.Seeders != 5 || g.Leechers != 8 || g.ScrapeSuccessCount != 2 {
				t.Errorf("aa not monotonic/counted: %+v", g)
			}
			if g := byIH["bb"]; g.Seeders != 1 || g.ScrapeSuccessCount != 1 {
				t.Errorf("bb wrong: %+v", g)
			}
		})
	}
}

func TestAllHistory(t *testing.T) {
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.UpsertTorrent(Torrent{InfoHash: "aa", FileName: "f"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertTorrent(Torrent{InfoHash: "bb", FileName: "g"}); err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Truncate(time.Second)
	for i := 0; i < 3; i++ {
		if err := s.ApplyHealth("aa", Health{Seeders: i + 1, At: base.Add(time.Duration(i) * time.Second)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ApplyHealth("bb", Health{Seeders: 7, At: base}); err != nil {
		t.Fatal(err)
	}

	var h Historian = s
	all, err := h.AllHistory(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("groups=%d, want 2", len(all))
	}
	aa := all["aa"]
	if len(aa) != 2 {
		t.Fatalf("aa history len=%d, want 2 (capped)", len(aa))
	}
	if aa[0].Seeders != 2 || aa[1].Seeders != 3 {
		t.Errorf("aa tail/order wrong: %+v", aa)
	}
	if len(all["bb"]) != 1 {
		t.Errorf("bb history len=%d, want 1", len(all["bb"]))
	}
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
