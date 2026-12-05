package mirror

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/zrthstr/torrent-swarm-health/internal/fetch"
	"github.com/zrthstr/torrent-swarm-health/internal/source"
)

type Stats struct {
	Saved   int
	Skipped int
	Missing int
	Failed  int
}

type outcome int

const (
	saved outcome = iota
	skipped
	missing
	failed
)

func Run(ctx context.Context, dir string, refs []source.Ref, fc *fetch.Client, concurrency int, onErr func(ref source.Ref, err error)) (Stats, error) {
	var st Stats
	if dir == "" {
		return st, fmt.Errorf("mirror: empty target directory")
	}
	if concurrency < 1 {
		concurrency = 1
	}

	var mu sync.Mutex
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var ctxErr error

	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			ctxErr = err
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(ref source.Ref) {
			defer wg.Done()
			defer func() { <-sem }()
			res, err := fetchOne(ctx, dir, ref, fc)
			mu.Lock()
			switch res {
			case saved:
				st.Saved++
			case skipped:
				st.Skipped++
			case missing:
				st.Missing++
			case failed:
				st.Failed++
			}
			mu.Unlock()
			if res == failed && onErr != nil {
				onErr(ref, err)
			}
		}(ref)
	}
	wg.Wait()
	return st, ctxErr
}

func fetchOne(ctx context.Context, dir string, ref source.Ref, fc *fetch.Client) (outcome, error) {
	name := safeName(ref.FileName)
	if name == "" {
		return failed, fmt.Errorf("unusable file name %q", ref.FileName)
	}
	dst := filepath.Join(dir, safeName(ref.Collection), name)
	if _, err := os.Stat(dst); err == nil {
		return skipped, nil
	}
	b, err := fc.Get(ctx, ref.URL)
	if err == fetch.ErrNotFound {
		return missing, nil
	}
	if err != nil {
		return failed, err
	}
	if err := writeFile(dst, b); err != nil {
		return failed, err
	}
	return saved, nil
}

func writeFile(dst string, b []byte) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func safeName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\\", "_")
	s = strings.ReplaceAll(s, "/", "_")
	for strings.Contains(s, "..") {
		s = strings.ReplaceAll(s, "..", "_")
	}
	return strings.Trim(s, ".")
}
