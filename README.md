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

Walking skeleton. Wired and compiling: config → source → fetch → parse
(infohash/trackers/size) → JSON store → JSON/HTML output. The tracker and DHT
probing is stubbed behind the `health.Prober` interface and is the next piece
to implement (on `github.com/anacrolix/torrent` and `github.com/anacrolix/dht`).

## Build

```
go build -o swarmhealth ./cmd/swarmhealth
```

## Use

```
cp config.example.json config.json   # then edit the collection URLs
./swarmhealth populate               # ingest torrent metadata from the source
./swarmhealth scrape                 # probe swarm health (stubbed for now)
./swarmhealth output                 # write output/torrents.json + output/index.html
```

## Layout

```
cmd/swarmhealth         CLI entrypoint
internal/config         config loading
internal/source         Source interface + registry
internal/source/httpindex  generic HTTP directory-listing source
internal/fetch          .torrent downloader (timeout + retries)
internal/torrentmeta    bencode decoder -> infohash/trackers/size
internal/store          Store interface + JSON backend (SQLite/Postgres: todo)
internal/health         swarm-health prober interface (+ stub)
internal/output         JSON + HTML renderers
```
