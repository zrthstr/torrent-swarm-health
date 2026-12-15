package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zrthstr/torrent-swarm-health/internal/store"
)

func TestSparkline(t *testing.T) {
	if got := Sparkline(nil); got != "" {
		t.Errorf("empty series = %q, want empty", got)
	}
	if got := Sparkline([]int{3, 3, 3}); got != "▁▁▁" {
		t.Errorf("flat series = %q", got)
	}
	got := Sparkline([]int{0, 5, 10})
	runes := []rune(got)
	if len(runes) != 3 {
		t.Fatalf("len = %d", len(runes))
	}
	if runes[0] != '▁' || runes[2] != '█' {
		t.Errorf("ramp = %q, want low..high", got)
	}
}

func TestWritePrometheus(t *testing.T) {
	now := time.Now().UTC()
	rows := []Row{
		{Torrent: store.Torrent{Collection: "comics", Seeders: 5, LastScraped: now}},
		{Torrent: store.Torrent{Collection: "comics", Seeders: 0, LastScraped: now}},
		{Torrent: store.Torrent{Collection: "comics", Seeders: 0}},
		{Torrent: store.Torrent{Collection: "fiction", Seeders: 3, LastScraped: now}},
	}

	path := filepath.Join(t.TempDir(), "sub", "swarmhealth.prom")
	if err := WritePrometheus(path, rows); err != nil {
		t.Fatalf("WritePrometheus: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	out := string(b)

	want := []string{
		`swarmhealth_torrents_known{collection="comics"} 3`,
		`swarmhealth_torrents_scraped{collection="comics"} 2`,
		`swarmhealth_torrents_alive{collection="comics"} 1`,
		`swarmhealth_seeders{collection="comics"} 5`,
		`swarmhealth_torrents_known{collection="fiction"} 1`,
		`swarmhealth_torrents_alive{collection="fiction"} 1`,
		"# TYPE swarmhealth_torrents_alive gauge",
		"swarmhealth_last_output_timestamp_seconds ",
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in:\n%s", w, out)
		}
	}
	if strings.Contains(out, ".tmp") {
		t.Errorf("temp file path leaked into output")
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temp file not cleaned up")
	}
}
