package localdir

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnumerateNonRecursive(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.torrent"))
	write(t, filepath.Join(dir, "b.torrent"))
	write(t, filepath.Join(dir, "note.txt"))
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	write(t, filepath.Join(dir, "sub", "c.torrent"))

	s := &Source{cfg: Config{Collections: map[string]Collection{"x": {Dir: dir}}}}
	refs, err := s.Enumerate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("got %d refs, want 2", len(refs))
	}
	for _, r := range refs {
		if !strings.HasPrefix(r.URL, "file://") {
			t.Errorf("url %q missing file:// prefix", r.URL)
		}
		if !strings.HasSuffix(r.FileName, ".torrent") {
			t.Errorf("filename %q", r.FileName)
		}
	}
}

func TestEnumerateRecursive(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.torrent"))
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	write(t, filepath.Join(dir, "sub", "c.torrent"))

	s := &Source{cfg: Config{Collections: map[string]Collection{"x": {Dir: dir, Recursive: true}}}}
	refs, err := s.Enumerate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("got %d refs, want 2", len(refs))
	}
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}
