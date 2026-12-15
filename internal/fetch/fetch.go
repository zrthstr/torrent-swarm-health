package fetch

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

var ErrNotFound = fmt.Errorf("fetch: not found")

type Client struct {
	http    *http.Client
	retries int
}

func New(timeout time.Duration, retries int) *Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if retries < 0 {
		retries = 0
	}
	return &Client{
		http:    &http.Client{Timeout: timeout},
		retries: retries,
	}
}

type retryable struct {
	status     int
	retryAfter time.Duration
	err        error
}

func (r *retryable) Error() string {
	if r.status != 0 {
		return fmt.Sprintf("status %d", r.status)
	}
	return r.err.Error()
}

func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	if strings.HasPrefix(url, "file://") {
		return readFile(strings.TrimPrefix(url, "file://"))
	}
	var lastErr error
	for attempt := 0; ; attempt++ {
		b, err := c.get(ctx, url)
		if err == nil {
			return b, nil
		}
		if err == ErrNotFound {
			return nil, err
		}
		lastErr = err
		r, ok := err.(*retryable)
		if !ok || attempt >= c.retries {
			break
		}
		if werr := wait(ctx, backoff(attempt, r.retryAfter)); werr != nil {
			return nil, werr
		}
	}
	return nil, fmt.Errorf("fetch %q after %d attempts: %w", url, c.retries+1, lastErr)
}

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &retryable{err: err}
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusOK:
		return io.ReadAll(resp.Body)
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return nil, &retryable{status: resp.StatusCode, retryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}
	default:
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
}

func wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func backoff(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}
	base := time.Second << attempt
	if base > 30*time.Second {
		base = 30 * time.Second
	}
	half := base / 2
	return half + time.Duration(rand.Int63n(int64(half)+1))
}

func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func readFile(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return b, nil
}
