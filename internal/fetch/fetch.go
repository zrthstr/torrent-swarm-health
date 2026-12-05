package fetch

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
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

func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	if strings.HasPrefix(url, "file://") {
		return readFile(strings.TrimPrefix(url, "file://"))
	}
	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		b, err := c.get(ctx, url)
		if err == nil {
			return b, nil
		}
		if err == ErrNotFound {
			return nil, err
		}
		lastErr = err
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
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		return io.ReadAll(resp.Body)
	case http.StatusNotFound:
		return nil, ErrNotFound
	default:
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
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
