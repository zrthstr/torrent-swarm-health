package torrentmeta

import (
	"os"
	"testing"
)

func TestParseRealFile(t *testing.T) {
	path := os.Getenv("TSH_TEST_TORRENT")
	if path == "" {
		t.Skip("set TSH_TEST_TORRENT to a .torrent file path")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.InfoHash) != 40 {
		t.Fatalf("infohash length = %d, want 40", len(m.InfoHash))
	}
	for _, c := range m.InfoHash {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			t.Fatalf("infohash not lowercase hex: %q", m.InfoHash)
		}
	}
	t.Logf("infohash=%s name=%q size=%d trackers=%d creation=%d",
		m.InfoHash, m.Name, m.SizeBytes, len(m.Trackers), m.CreationDate)
}
