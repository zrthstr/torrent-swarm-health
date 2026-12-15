package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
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

func TestGetRetriesOn5xxThenSucceeds(t *testing.T) {
	var n int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer ts.Close()

	c := New(5*time.Second, 3)
	b, err := c.Get(context.Background(), ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "ok" {
		t.Errorf("got %q", b)
	}
	if got := atomic.LoadInt32(&n); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

func TestGetRetriesOn429WithRetryAfter(t *testing.T) {
	var n int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer ts.Close()

	c := New(5*time.Second, 3)
	start := time.Now()
	b, err := c.Get(context.Background(), ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "ok" {
		t.Errorf("got %q", b)
	}
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Errorf("elapsed %v, want >= 1s from Retry-After", elapsed)
	}
	if got := atomic.LoadInt32(&n); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

func TestGetNoRetryOnUnexpectedStatus(t *testing.T) {
	var n int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer ts.Close()

	c := New(5*time.Second, 5)
	if _, err := c.Get(context.Background(), ts.URL); err == nil {
		t.Fatal("want error")
	}
	if got := atomic.LoadInt32(&n); got != 1 {
		t.Errorf("attempts = %d, want 1 (no retry)", got)
	}
}

func TestGetExhaustsRetries(t *testing.T) {
	var n int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	c := New(5*time.Second, 1)
	if _, err := c.Get(context.Background(), ts.URL); err == nil {
		t.Fatal("want error after exhausting retries")
	}
	if got := atomic.LoadInt32(&n); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

func TestGetRetriesOnNetworkError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	url := ts.URL
	ts.Close()

	c := New(2*time.Second, 1)
	if _, err := c.Get(context.Background(), url); err == nil {
		t.Fatal("want error for unreachable server")
	}
}

func TestGetContextCancelDuringBackoff(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer ts.Close()

	c := New(5*time.Second, 5)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := c.Get(ctx, ts.URL)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want context.DeadlineExceeded", err)
	}
}

func TestParseRetryAfter(t *testing.T) {
	if d := parseRetryAfter(""); d != 0 {
		t.Errorf("empty: got %v, want 0", d)
	}
	if d := parseRetryAfter("5"); d != 5*time.Second {
		t.Errorf("seconds: got %v, want 5s", d)
	}
	if d := parseRetryAfter("-3"); d != 0 {
		t.Errorf("negative: got %v, want 0", d)
	}
	if d := parseRetryAfter("garbage"); d != 0 {
		t.Errorf("garbage: got %v, want 0", d)
	}
	future := time.Now().Add(10 * time.Second).UTC().Format(http.TimeFormat)
	if d := parseRetryAfter(future); d <= 0 || d > 11*time.Second {
		t.Errorf("future date: got %v, want (0, 11s]", d)
	}
	past := time.Now().Add(-10 * time.Second).UTC().Format(http.TimeFormat)
	if d := parseRetryAfter(past); d != 0 {
		t.Errorf("past date: got %v, want 0", d)
	}
}

func TestBackoff(t *testing.T) {
	if d := backoff(0, 2*time.Second); d != 2*time.Second {
		t.Errorf("Retry-After precedence: got %v, want 2s", d)
	}
	for attempt := 0; attempt <= 6; attempt++ {
		base := time.Second << attempt
		if base > 30*time.Second {
			base = 30 * time.Second
		}
		half := base / 2
		d := backoff(attempt, 0)
		if d < half || d > base {
			t.Errorf("attempt %d: got %v, want [%v, %v]", attempt, d, half, base)
		}
	}
}
