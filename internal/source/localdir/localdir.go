package localdir

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/zrthstr/torrent-swarm-health/internal/source"
)

func init() {
	source.Register("localdir", func(params json.RawMessage) (source.Source, error) {
		var cfg Config
		if len(params) > 0 {
			dec := json.NewDecoder(bytes.NewReader(params))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&cfg); err != nil {
				return nil, fmt.Errorf("localdir source params: %w", err)
			}
		}
		if len(cfg.Collections) == 0 {
			return nil, fmt.Errorf("localdir source: no collections configured")
		}
		return &Source{cfg: cfg}, nil
	})
}

type Config struct {
	Collections map[string]Collection `json:"collections"`
}

type Collection struct {
	Dir       string `json:"dir"`
	Recursive bool   `json:"recursive"`
}

type Source struct {
	cfg Config
}

func (s *Source) Name() string { return "localdir" }

func (s *Source) Enumerate(_ context.Context) ([]source.Ref, error) {
	var refs []source.Ref
	for name, c := range s.cfg.Collections {
		got, err := enumerate(name, c)
		if err != nil {
			return nil, fmt.Errorf("collection %q: %w", name, err)
		}
		refs = append(refs, got...)
	}
	return refs, nil
}

func enumerate(name string, c Collection) ([]source.Ref, error) {
	var refs []source.Ref
	add := func(p string) error {
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		refs = append(refs, source.Ref{
			Source:     "localdir",
			Collection: name,
			FileName:   filepath.Base(abs),
			URL:        "file://" + abs,
		})
		return nil
	}

	if c.Recursive {
		err := filepath.WalkDir(c.Dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".torrent") {
				return nil
			}
			return add(p)
		})
		return refs, err
	}

	entries, err := os.ReadDir(c.Dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".torrent") {
			continue
		}
		if err := add(filepath.Join(c.Dir, e.Name())); err != nil {
			return nil, err
		}
	}
	return refs, nil
}
