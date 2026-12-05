package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/zrthstr/torrent-swarm-health/internal/config"
	"github.com/zrthstr/torrent-swarm-health/internal/fetch"
	"github.com/zrthstr/torrent-swarm-health/internal/health"
	"github.com/zrthstr/torrent-swarm-health/internal/output"
	"github.com/zrthstr/torrent-swarm-health/internal/source"
	"github.com/zrthstr/torrent-swarm-health/internal/store"
	"github.com/zrthstr/torrent-swarm-health/internal/torrentmeta"

	_ "github.com/zrthstr/torrent-swarm-health/internal/source/httpindex"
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

	st, err := openStore(cfg)
	if err != nil {
		fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	switch args[0] {
	case "populate":
		err = runPopulate(ctx, cfg, st)
	case "scrape":
		err = runScrape(ctx, cfg, st)
	case "output":
		err = runOutput(cfg, st)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fatal(err)
	}
	if err := st.Flush(); err != nil {
		fatal(err)
	}
}

func openStore(cfg *config.Config) (store.Store, error) {
	switch cfg.Store.Type {
	case "json":
		return store.OpenJSON(cfg.Store.Path)
	default:
		return nil, fmt.Errorf("unsupported store type %q (sqlite/postgres: todo)", cfg.Store.Type)
	}
}

func runPopulate(ctx context.Context, cfg *config.Config, st store.Store) error {
	src, err := source.New(cfg.Source.Type, cfg.Source.Params)
	if err != nil {
		return err
	}
	refs, err := src.Enumerate(ctx)
	if err != nil {
		return err
	}
	fc := fetch.New(15*time.Second, 2)

	var added, missing, failed int
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			break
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
	fmt.Printf("populate: %d refs, %d stored, %d missing, %d failed\n", len(refs), added, missing, failed)
	return nil
}

func runScrape(ctx context.Context, cfg *config.Config, st store.Store) error {
	torrents, err := st.List()
	if err != nil {
		return err
	}
	prober := health.NewStub()

	var ok, failed int
	for _, t := range torrents {
		if err := ctx.Err(); err != nil {
			break
		}
		h, err := prober.Probe(ctx, t.InfoHash, t.Trackers)
		if err != nil {
			failed++
			continue
		}
		if err := st.ApplyHealth(t.InfoHash, h); err != nil {
			return err
		}
		ok++
	}
	fmt.Printf("scrape: %d torrents, %d updated, %d failed\n", len(torrents), ok, failed)
	if ok == 0 && failed > 0 {
		fmt.Printf("note: probing is stubbed; wire health.Prober on anacrolix tracker+dht\n")
	}
	return nil
}

func runOutput(cfg *config.Config, st store.Store) error {
	torrents, err := st.List()
	if err != nil {
		return err
	}
	if cfg.Output.JSON != "" {
		if err := output.WriteJSON(cfg.Output.JSON, torrents); err != nil {
			return err
		}
	}
	if cfg.Output.HTML != "" {
		if err := output.WriteHTML(cfg.Output.HTML, torrents); err != nil {
			return err
		}
	}
	fmt.Printf("output: %d torrents written\n", len(torrents))
	return nil
}

func usage() {
	fmt.Fprint(os.Stderr, `tsh - torrent swarm health

usage:
  tsh [-config path] <command>

commands:
  populate   enumerate the configured source and ingest torrent metadata
  scrape     probe swarm health for stored torrents and record maxima
  output     render JSON and HTML from stored state

flags:
  -config    path to config file (default "config.json")
`)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
