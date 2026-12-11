package health

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/types/infohash"
)

func TestProbeBatchMapsAcrossBatchBoundary(t *testing.T) {
	const n = maxScrapeBatch + 5

	want := map[string]int{}
	refs := make([]TorrentRef, 0, n)
	for i := 0; i < n; i++ {
		hex := fmt.Sprintf("%040x", i+1)
		want[hex] = i + 1
	}

	var seenBatches []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hashes := r.URL.Query()["info_hash"]
		seenBatches = append(seenBatches, len(hashes))
		files := map[string]map[string]int{}
		for _, raw := range hashes {
			var ih infohash.T
			copy(ih[:], raw)
			hex := ih.HexString()
			files[raw] = map[string]int{
				"complete":   want[hex],
				"incomplete": want[hex] * 2,
				"downloaded": want[hex] * 3,
			}
		}
		b, err := bencode.Marshal(map[string]any{"files": files})
		if err != nil {
			t.Errorf("marshal: %v", err)
			return
		}
		w.Write(b)
	}))
	defer srv.Close()

	tr := srv.URL + "/announce"
	for hex := range want {
		refs = append(refs, TorrentRef{InfoHash: hex, Trackers: []string{tr}})
	}

	p, err := New(Config{TrackerTimeout: 5 * time.Second, DHTEnabled: false})
	if err != nil {
		t.Fatalf("new prober: %v", err)
	}
	defer p.Close()

	res := p.ProbeBatch(context.Background(), refs, 4, 4)

	if len(res) != n {
		t.Fatalf("got %d results, want %d", len(res), n)
	}
	for hex, s := range want {
		h, ok := res[hex]
		if !ok {
			t.Fatalf("missing result for %s", hex)
		}
		if h.Seeders != s || h.Leechers != s*2 || h.Completed != s*3 {
			t.Errorf("%s: got s=%d l=%d c=%d, want s=%d l=%d c=%d",
				hex, h.Seeders, h.Leechers, h.Completed, s, s*2, s*3)
		}
	}

	for _, sz := range seenBatches {
		if sz > maxScrapeBatch {
			t.Errorf("batch of %d exceeds max %d", sz, maxScrapeBatch)
		}
	}
}

func TestProbeBatchNoTrackersNoDHT(t *testing.T) {
	p, err := New(Config{DHTEnabled: false})
	if err != nil {
		t.Fatalf("new prober: %v", err)
	}
	defer p.Close()

	refs := []TorrentRef{
		{InfoHash: fmt.Sprintf("%040x", 1), Trackers: []string{"wss://unsupported.example"}},
		{InfoHash: fmt.Sprintf("%040x", 2), Trackers: nil},
	}
	res := p.ProbeBatch(context.Background(), refs, 4, 4)
	if len(res) != 0 {
		t.Fatalf("got %d results, want 0", len(res))
	}
}
