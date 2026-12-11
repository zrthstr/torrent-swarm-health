package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

type JSONStore struct {
	path string
	mu   sync.Mutex
	data map[string]Torrent
}

func OpenJSON(path string) (*JSONStore, error) {
	s := &JSONStore{path: path, data: map[string]Torrent{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("open json store %q: %w", path, err)
	}
	if len(b) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return nil, fmt.Errorf("parse json store %q: %w", path, err)
	}
	return s, nil
}

func (s *JSONStore) UpsertTorrent(t Torrent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev, ok := s.data[t.InfoHash]; ok {
		t.Seeders = prev.Seeders
		t.Leechers = prev.Leechers
		t.Completed = prev.Completed
		t.DHTPeers = prev.DHTPeers
		t.LastScraped = prev.LastScraped
		t.ScrapeSuccessCount = prev.ScrapeSuccessCount
	}
	s.data[t.InfoHash] = t
	return nil
}

func (s *JSONStore) List() ([]Torrent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Torrent, 0, len(s.data))
	for _, t := range s.data {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Collection != out[j].Collection {
			return out[i].Collection < out[j].Collection
		}
		return out[i].FileName < out[j].FileName
	})
	return out, nil
}

func (s *JSONStore) ApplyHealth(infoHash string, h Health) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.data[infoHash]
	if !ok {
		return fmt.Errorf("apply health: unknown infohash %q", infoHash)
	}
	t.Seeders = max(t.Seeders, h.Seeders)
	t.Leechers = max(t.Leechers, h.Leechers)
	t.Completed = max(t.Completed, h.Completed)
	t.DHTPeers = max(t.DHTPeers, h.DHTPeers)
	t.LastScraped = h.At
	t.ScrapeSuccessCount++
	s.data[infoHash] = t
	return nil
}

func (s *JSONStore) ApplyHealthBatch(hs map[string]Health) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	applied := 0
	for ih, h := range hs {
		t, ok := s.data[ih]
		if !ok {
			continue
		}
		t.Seeders = max(t.Seeders, h.Seeders)
		t.Leechers = max(t.Leechers, h.Leechers)
		t.Completed = max(t.Completed, h.Completed)
		t.DHTPeers = max(t.DHTPeers, h.DHTPeers)
		t.LastScraped = h.At
		t.ScrapeSuccessCount++
		s.data[ih] = t
		applied++
	}
	return applied, nil
}

func (s *JSONStore) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if dir := filepath.Dir(s.path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *JSONStore) Close() error { return nil }
