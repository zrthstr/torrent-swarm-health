package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/zrthstr/torrent-swarm-health/internal/config"
	"github.com/zrthstr/torrent-swarm-health/internal/fetch"
	"github.com/zrthstr/torrent-swarm-health/internal/health"
	"github.com/zrthstr/torrent-swarm-health/internal/mirror"
	"github.com/zrthstr/torrent-swarm-health/internal/output"
	"github.com/zrthstr/torrent-swarm-health/internal/source"
	"github.com/zrthstr/torrent-swarm-health/internal/store"
	"github.com/zrthstr/torrent-swarm-health/internal/torrentmeta"

	_ "github.com/zrthstr/torrent-swarm-health/internal/source/httpindex"
	_ "github.com/zrthstr/torrent-swarm-health/internal/source/localdir"
)

func main() {
	cfgPath := flag.String("config", "config.json", "path to config file")
	flag.Usage = usage
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "populate":
		err = withStore(cfg, func(st store.Store) error { return runPopulate(ctx, cfg, st) })
	case "scrape":
		err = withStore(cfg, func(st store.Store) error { return runScrape(ctx, cfg, st) })
	case "daemon":
		err = withStore(cfg, func(st store.Store) error { return runDaemon(ctx, cfg, st) })
	case "output":
		err = withStore(cfg, func(st store.Store) error { return runOutput(cfg, st) })
	case "mirror":
		err = runMirror(ctx, cfg)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fatal(err)
	}
}

func withStore(cfg *config.Config, fn func(store.Store) error) error {
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := fn(st); err != nil {
		return err
	}
	return st.Flush()
}

func openStore(cfg *config.Config) (store.Store, error) {
	switch cfg.Store.Type {
	case "json":
		return store.OpenJSON(cfg.Store.Path)
	case "sqlite":
		return store.OpenSQLite(cfg.Store.Path)
	default:
		return nil, fmt.Errorf("unsupported store type %q (json, sqlite)", cfg.Store.Type)
	}
}

func runPopulate(ctx context.Context, cfg *config.Config, st store.Store) error {
	src, err := populateSource(cfg)
	if err != nil {
		return err
	}
	refs, err := src.Enumerate(ctx)
	if err != nil {
		return err
	}
	fc := fetch.New(15*time.Second, 2)

	known := map[string]bool{}
	if existing, err := st.List(); err == nil {
		for _, t := range existing {
			if t.URL != "" {
				known[t.URL] = true
			}
		}
	}

	var added, skipped, missing, failed int
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			break
		}
		if known[ref.URL] {
			skipped++
			continue
		}
		b, err := fc.Get(ctx, ref.URL)
		if err == fetch.ErrNotFound {
			missing++
			continue
		}
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "fetch %s: %v\n", ref.FileName, err)
			continue
		}
		meta, err := torrentmeta.Parse(b)
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "parse %s: %v\n", ref.FileName, err)
			continue
		}
		if err := st.UpsertTorrent(store.Torrent{
			InfoHash:     meta.InfoHash,
			Source:       ref.Source,
			Collection:   ref.Collection,
			SourceID:     ref.ID,
			FileName:     ref.FileName,
			URL:          ref.URL,
			Name:         meta.Name,
			SizeBytes:    meta.SizeBytes,
			Trackers:     meta.Trackers,
			CreationDate: meta.CreationDate,
		}); err != nil {
			return err
		}
		added++
	}
	fmt.Printf("populate: %d refs, %d stored, %d skipped, %d missing, %d failed\n", len(refs), added, skipped, missing, failed)
	return nil
}

func newProber(cfg *config.Config) (*health.Prober, error) {
	return health.New(health.Config{
		TrackerTimeout: time.Duration(cfg.Health.TrackerTimeoutSec) * time.Second,
		DHTEnabled:     cfg.Health.DHTEnabled,
		DHTTimeout:     time.Duration(cfg.Health.DHTTimeoutSec) * time.Second,
		DHTNodesPath:   cfg.Health.DHTNodesPath,
	})
}

func runScrape(ctx context.Context, cfg *config.Config, st store.Store) error {
	prober, err := newProber(cfg)
	if err != nil {
		return err
	}
	defer prober.Close()
	return scrapeOnce(ctx, cfg, st, prober)
}

func runDaemon(ctx context.Context, cfg *config.Config, st store.Store) error {
	prober, err := newProber(cfg)
	if err != nil {
		return err
	}
	defer prober.Close()

	interval := time.Duration(cfg.Daemon.IntervalSec) * time.Second
	for {
		start := time.Now()
		if err := scrapeOnce(ctx, cfg, st, prober); err != nil {
			fmt.Fprintf(os.Stderr, "daemon scrape: %v\n", err)
		} else if ctx.Err() == nil {
			if err := runOutput(cfg, st); err != nil {
				fmt.Fprintf(os.Stderr, "daemon output: %v\n", err)
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		if err := st.Flush(); err != nil {
			fmt.Fprintf(os.Stderr, "daemon flush: %v\n", err)
		}
		if n, err := prober.SaveNodes(); err == nil && n > 0 {
			fmt.Printf("daemon: dht routing table persisted (%d nodes)\n", n)
		}
		wait := interval - time.Since(start)
		if wait < minDaemonWait {
			wait = minDaemonWait
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

const minDaemonWait = 30 * time.Second

func scrapeOnce(ctx context.Context, cfg *config.Config, st store.Store, prober *health.Prober) error {
	torrents, err := st.List()
	if err != nil {
		return err
	}
	torrents = selectForScrape(torrents, cfg.Scrape)

	refs := make([]health.TorrentRef, len(torrents))
	for i, t := range torrents {
		refs[i] = health.TorrentRef{InfoHash: t.InfoHash, Trackers: t.Trackers}
	}

	res := prober.ProbeBatch(ctx, refs, cfg.Health.TrackerConcurrency, cfg.Health.Concurrency)

	var ok, failed int
	for _, t := range torrents {
		h, present := res[t.InfoHash]
		if !present {
			failed++
			continue
		}
		if err := st.ApplyHealth(t.InfoHash, h); err != nil {
			failed++
			continue
		}
		ok++
	}

	fmt.Printf("scrape: %d torrents, %d updated, %d failed\n", len(torrents), ok, failed)
	return nil
}

func runMirror(ctx context.Context, cfg *config.Config) error {
	if cfg.Mirror.Dir == "" {
		return fmt.Errorf("mirror: config.mirror.dir is empty; set it to a target directory")
	}
	src, err := source.New(cfg.Source.Type, cfg.Source.Params)
	if err != nil {
		return err
	}
	refs, err := src.Enumerate(ctx)
	if err != nil {
		return err
	}
	fc := fetch.New(30*time.Second, 2)
	st, err := mirror.Run(ctx, cfg.Mirror.Dir, refs, fc, cfg.Mirror.Concurrency, func(ref source.Ref, err error) {
		fmt.Fprintf(os.Stderr, "mirror %s: %v\n", ref.FileName, err)
	})
	if err != nil {
		return err
	}
	fmt.Printf("mirror: %d refs, %d saved, %d skipped, %d missing, %d failed\n",
		len(refs), st.Saved, st.Skipped, st.Missing, st.Failed)
	return nil
}

func populateSource(cfg *config.Config) (source.Source, error) {
	if cfg.Populate.FromMirror {
		if cfg.Mirror.Dir == "" {
			return nil, fmt.Errorf("populate.from_mirror is set but mirror.dir is empty")
		}
		params, err := mirrorLocaldirParams(cfg.Mirror.Dir)
		if err != nil {
			return nil, err
		}
		return source.New("localdir", params)
	}
	return source.New(cfg.Source.Type, cfg.Source.Params)
}

func mirrorLocaldirParams(dir string) (json.RawMessage, error) {
	type coll struct {
		Dir       string `json:"dir"`
		Recursive bool   `json:"recursive,omitempty"`
	}
	collections := map[string]coll{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read mirror dir %q: %w", dir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			collections[e.Name()] = coll{Dir: filepath.Join(dir, e.Name())}
		}
	}
	if len(collections) == 0 {
		collections[filepath.Base(dir)] = coll{Dir: dir, Recursive: true}
	}
	return json.Marshal(struct {
		Collections map[string]coll `json:"collections"`
	}{Collections: collections})
}

func selectForScrape(torrents []store.Torrent, sc config.ScrapeConfig) []store.Torrent {
	if len(sc.Collections) > 0 {
		keep := map[string]bool{}
		for _, c := range sc.Collections {
			keep[c] = true
		}
		var filtered []store.Torrent
		for _, t := range torrents {
			if keep[t.Collection] {
				filtered = append(filtered, t)
			}
		}
		torrents = filtered
	}
	if sc.Limit > 0 && len(torrents) > sc.Limit {
		torrents = torrents[:sc.Limit]
	}
	return torrents
}

func runOutput(cfg *config.Config, st store.Store) error {
	torrents, err := st.List()
	if err != nil {
		return err
	}
	hist, _ := st.(store.Historian)

	rows := make([]output.Row, 0, len(torrents))
	for _, t := range torrents {
		row := output.Row{Torrent: t}
		if hist != nil {
			if samples, err := hist.History(t.InfoHash, 40); err == nil && len(samples) > 0 {
				seeders := make([]int, 0, len(samples))
				for _, s := range samples {
					row.History = append(row.History, output.HistPoint{
						At: s.At, Seeders: s.Seeders, Leechers: s.Leechers,
						Completed: s.Completed, DHTPeers: s.DHTPeers,
					})
					seeders = append(seeders, s.Seeders)
				}
				row.Sparkline = output.Sparkline(seeders)
			}
		}
		rows = append(rows, row)
	}

	if cfg.Output.JSON != "" {
		if err := output.WriteJSON(cfg.Output.JSON, rows); err != nil {
			return err
		}
	}
	if cfg.Output.HTML != "" {
		if err := output.WriteHTML(cfg.Output.HTML, rows); err != nil {
			return err
		}
	}
	if cfg.Output.Prometheus != "" {
		if err := output.WritePrometheus(cfg.Output.Prometheus, rows); err != nil {
			return err
		}
	}
	fmt.Printf("output: %d torrents written\n", len(rows))
	return nil
}

func usage() {
	fmt.Fprint(os.Stderr, `swarmhealth - torrent swarm health

usage:
  swarmhealth [-config path] <command>

commands:
  populate   enumerate the configured source and ingest torrent metadata
  scrape     probe swarm health for stored torrents and record maxima
  daemon     scrape + output on a loop, keeping one warm DHT node between cycles
  output     render JSON and HTML from stored state
  mirror     download every .torrent from the source into config.mirror.dir

flags:
  -config    path to config file (default "config.json")
`)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
