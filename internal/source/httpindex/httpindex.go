package httpindex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"time"

	"github.com/zrthstr/torrent-swarm-health/internal/source"
)

func init() {
	source.Register("httpindex", func(params json.RawMessage) (source.Source, error) {
		var cfg Config
		if len(params) > 0 {
			dec := json.NewDecoder(bytes.NewReader(params))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&cfg); err != nil {
				return nil, fmt.Errorf("httpindex source params: %w", err)
			}
		}
		if len(cfg.Collections) == 0 {
			return nil, fmt.Errorf("httpindex source: no collections configured")
		}
		timeout := time.Duration(cfg.TimeoutSec) * time.Second
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		return &Source{cfg: cfg, http: &http.Client{Timeout: timeout}}, nil
	})
}

type Config struct {
	TimeoutSec  int                   `json:"timeout_sec"`
	Collections map[string]Collection `json:"collections"`
}

type Collection struct {
	URL   string `json:"url"`
	Match string `json:"match"`
}

type Source struct {
	cfg  Config
	http *http.Client
}

func (s *Source) Name() string { return "httpindex" }

func (s *Source) Enumerate(ctx context.Context) ([]source.Ref, error) {
	var refs []source.Ref
	for name, c := range s.cfg.Collections {
		got, err := s.enumerate(ctx, name, c)
		if err != nil {
			return nil, fmt.Errorf("collection %q: %w", name, err)
		}
		refs = append(refs, got...)
	}
	return refs, nil
}

var hrefRE = regexp.MustCompile(`(?i)href\s*=\s*["']([^"']+)["']`)

func (s *Source) enumerate(ctx context.Context, name string, c Collection) ([]source.Ref, error) {
	base, err := url.Parse(c.URL)
	if err != nil {
		return nil, fmt.Errorf("bad url %q: %w", c.URL, err)
	}
	pattern := c.Match
	if pattern == "" {
		pattern = `(?i)\.torrent$`
	}
	match, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("bad match regexp %q: %w", pattern, err)
	}

	body, err := s.get(ctx, c.URL)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	var refs []source.Ref
	for _, m := range hrefRE.FindAllSubmatch(body, -1) {
		href := string(m[1])
		if !match.MatchString(href) {
			continue
		}
		ref, err := base.Parse(href)
		if err != nil {
			continue
		}
		abs := ref.String()
		if seen[abs] {
			continue
		}
		seen[abs] = true
		refs = append(refs, source.Ref{
			Source:     "httpindex",
			Collection: name,
			FileName:   path.Base(ref.Path),
			URL:        abs,
		})
	}
	return refs, nil
}

func (s *Source) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("index %q: status %d", u, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
