# torrent-swarm-health

A small, source-agnostic monitor for the swarm health of a set of torrents:
seeders, leechers, completed downloads (via UDP/HTTP tracker scraping) and peer
counts from the DHT swarm. It renders the results as JSON and a static HTML
page.

The core knows nothing about any particular torrent provider. A `Source`
enumerates the torrents to watch; where they come from is pure configuration.
The default `httpindex` source points at any HTTP directory listing (e.g. an
nginx/Apache autoindex) and picks up every `*.torrent` link, treating each
configured directory as a named collection.

## Status

Working end to end: config → source → fetch → parse (infohash/trackers/size)
→ swarm-health probe → store → JSON/HTML output. Probing uses
`github.com/anacrolix/torrent` for concurrent UDP/HTTP tracker scraping and
`github.com/anacrolix/dht` for a DHT swarm peer count.

Stores: JSON (latest reading only) or SQLite. The SQLite backend also records
every scrape as a time-series `sample`, so `output` renders a per-torrent
seeders sparkline in the HTML and a `history` array in the JSON.

## Build

```
go build -o swarmhealth ./cmd/swarmhealth
```

## Use

```
cp config.example.json config.json   # then edit the collection URLs
./swarmhealth populate               # ingest torrent metadata from the source
./swarmhealth scrape                 # probe swarm health (trackers + DHT)
./swarmhealth output                 # write output/torrents.json + output/index.html
./swarmhealth mirror                 # download every .torrent from the source into config.mirror.dir
```

`mirror` reuses the same source enumeration and fetcher to save every `.torrent`
locally (skipping files already present), concurrently (`mirror.concurrency`), so
a full local copy of a collection needs no extra tooling.

### Recommended pipeline (mirror once, work off it)

Fetching every `.torrent` over the network repeatedly is slow. Instead, mirror
the collections once, then feed the DB from that local copy:

1. `mirror` — download all `.torrent` files to `mirror.dir` (network; one-time
   plus incremental).
2. `populate` with `"populate": {"from_mirror": true}` — reads `mirror.dir`
   (`file://`, disk-speed) and parses **every** torrent into the DB, one
   collection per mirror subdirectory. No network, so all infohashes land fast.
3. `scrape` — the only ongoing network cost (tracker + DHT). Restrict it with
   `"scrape": {"collections": ["scimag"], "limit": 0}` so the DB can hold every
   torrent while health is probed over just a subset.
4. `output` — render.

### Metrics (Prometheus)

Set `output.prometheus` to a path and each `output` (and each `daemon` cycle)
writes a Prometheus textfile there — atomically, via a temp file plus rename —
for the node_exporter textfile collector to expose. It carries per-collection
gauges `swarmhealth_torrents_{known,scraped,alive}` and `swarmhealth_seeders`,
plus `swarmhealth_last_output_timestamp_seconds` for staleness alerting. Point
it at the collector directory, e.g.
`/var/lib/node_exporter/textfile_collector/swarmhealth.prom`.

`scrape` probes trackers and DHT in parallel: tracker scrapes are grouped per
tracker and batched (up to 70 infohashes per request over one reused
connection), while a full DHT pass runs concurrently. `health.concurrency` sizes
the DHT workers and `health.tracker_concurrency` the parallel trackers.

## Layout

```
cmd/swarmhealth         CLI entrypoint
internal/config         config loading
internal/source         Source interface + registry
internal/source/httpindex  generic HTTP directory-listing source
internal/fetch          .torrent downloader (timeout + retries)
internal/torrentmeta    bencode decoder -> infohash/trackers/size
internal/store          Store interface + JSON and SQLite backends
internal/health         swarm-health prober (anacrolix tracker + dht)
internal/output         JSON + HTML renderers
internal/mirror         save every enumerated .torrent to disk
nix/module.nix          NixOS service module (used by flake.nix)
deploy/                 systemd units, nginx drop-in, deploy guide
```

## Deploy

A Nix flake exposes the binary (`packages.<system>.swarmhealth`) and a NixOS
module (`nixosModules.swarmhealth`). For that or the native static-binary path,
see [deploy/README.md](deploy/README.md).
