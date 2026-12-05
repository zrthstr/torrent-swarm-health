package mirror

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zrthstr/torrent-swarm-health/internal/fetch"
	"github.com/zrthstr/torrent-swarm-health/internal/source"
)

type Stats struct {
	Saved   int
	Skipped int
	Missing int
	Failed  int
}

func Run(ctx context.Context, dir string, refs []source.Ref, fc *fetch.Client, onErr func(ref source.Ref, err error)) (Stats, error) {
	var st Stats
	if dir == "" {
		return st, fmt.Errorf("mirror: empty target directory")
	}
	report := func(ref source.Ref, err error) {
		st.Failed++
		if onErr != nil {
			onErr(ref, err)
		}
	}
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return st, err
		}
		name := safeName(ref.FileName)
		if name == "" {
			report(ref, fmt.Errorf("unusable file name %q", ref.FileName))
			continue
		}
		dst := filepath.Join(dir, safeName(ref.Collection), name)
		if _, err := os.Stat(dst); err == nil {
			st.Skipped++
			continue
		}
		b, err := fc.Get(ctx, ref.URL)
		if err == fetch.ErrNotFound {
			st.Missing++
			continue
		}
		if err != nil {
			report(ref, err)
			continue
		}
		if err := writeFile(dst, b); err != nil {
			report(ref, err)
			continue
		}
		st.Saved++
	}
	return st, nil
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
