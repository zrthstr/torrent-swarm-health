package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGetFileURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.torrent")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := New(5*time.Second, 0)
	b, err := c.Get(context.Background(), "file://"+path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello" {
		t.Errorf("got %q", b)
	}

	if _, err := c.Get(context.Background(), "file://"+path+".nope"); err != ErrNotFound {
		t.Errorf("missing file: got %v, want ErrNotFound", err)
	}
}

func TestGetHTTP(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer ts.Close()

	c := New(5*time.Second, 1)
	b, err := c.Get(context.Background(), ts.URL+"/x.torrent")
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "ok" {
		t.Errorf("got %q", b)
	}

	if _, err := c.Get(context.Background(), ts.URL+"/missing"); err != ErrNotFound {
		t.Errorf("404: got %v, want ErrNotFound", err)
	}
}
