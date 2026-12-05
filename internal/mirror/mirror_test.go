package mirror

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zrthstr/torrent-swarm-health/internal/fetch"
	"github.com/zrthstr/torrent-swarm-health/internal/source"
)

func TestRun(t *testing.T) {
	srcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "a.torrent"), []byte("AAA"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "b.torrent"), []byte("BBB"), 0o644); err != nil {
		t.Fatal(err)
	}

	refs := []source.Ref{
		{Collection: "col", FileName: "a.torrent", URL: "file://" + filepath.Join(srcDir, "a.torrent")},
		{Collection: "col", FileName: "b.torrent", URL: "file://" + filepath.Join(srcDir, "b.torrent")},
		{Collection: "col", FileName: "gone.torrent", URL: "file://" + filepath.Join(srcDir, "gone.torrent")},
		{Collection: "../escape", FileName: "../../evil.torrent", URL: "file://" + filepath.Join(srcDir, "a.torrent")},
	}

	fc := fetch.New(5*time.Second, 0)
	dst := t.TempDir()

	st, err := Run(context.Background(), dst, refs, fc, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Saved != 3 || st.Missing != 1 || st.Skipped != 0 || st.Failed != 0 {
		t.Fatalf("first run stats = %+v", st)
	}

	got, err := os.ReadFile(filepath.Join(dst, "col", "a.torrent"))
	if err != nil || string(got) != "AAA" {
		t.Fatalf("a.torrent content = %q err=%v", got, err)
	}

	for _, p := range []string{filepath.Join(dst, "..", "evil.torrent"), filepath.Join(dst, "..", "..", "evil.torrent")} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("path traversal escaped to %s", p)
		}
	}

	st2, err := Run(context.Background(), dst, refs, fc, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st2.Saved != 0 || st2.Skipped != 3 || st2.Missing != 1 {
		t.Fatalf("second run stats = %+v (want all skipped)", st2)
	}
}

func TestRunEmptyDir(t *testing.T) {
	if _, err := Run(context.Background(), "", nil, fetch.New(time.Second, 0), 4, nil); err == nil {
		t.Error("empty dir should error")
	}
}
