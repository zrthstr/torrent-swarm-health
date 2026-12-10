package health

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/torrent/tracker"
	"github.com/anacrolix/torrent/types/infohash"

	"github.com/zrthstr/torrent-swarm-health/internal/store"
)

type Config struct {
	TrackerTimeout time.Duration
	DHTEnabled     bool
	DHTTimeout     time.Duration
	DHTNodesPath   string
}

type Prober struct {
	trackerTimeout time.Duration
	dhtTimeout     time.Duration
	dht            *dht.Server
	dhtNodesPath   string
}

func New(cfg Config) (*Prober, error) {
	p := &Prober{trackerTimeout: cfg.TrackerTimeout, dhtTimeout: cfg.DHTTimeout, dhtNodesPath: cfg.DHTNodesPath}
	if p.trackerTimeout <= 0 {
		p.trackerTimeout = 5 * time.Second
	}
	if p.dhtTimeout <= 0 {
		p.dhtTimeout = 15 * time.Second
	}
	if cfg.DHTEnabled {
		conn, err := net.ListenPacket("udp", ":0")
		if err != nil {
			return nil, err
		}
		dc := dht.NewDefaultServerConfig()
		dc.Conn = conn
		s, err := dht.NewServer(dc)
		if err != nil {
			conn.Close()
			return nil, err
		}
		p.dht = s
		if p.dhtNodesPath != "" {
			p.dht.AddNodesFromFile(p.dhtNodesPath)
		}
	}
	return p, nil
}

func (p *Prober) SaveNodes() (int, error) {
	if p.dht == nil || p.dhtNodesPath == "" {
		return 0, nil
	}
	ns := p.dht.Nodes()
	if err := dht.WriteNodesToFile(ns, p.dhtNodesPath); err != nil {
		return 0, err
	}
	return len(ns), nil
}

func (p *Prober) Close() error {
	if p.dht != nil {
		p.SaveNodes()
		p.dht.Close()
	}
	return nil
}

func (p *Prober) Probe(ctx context.Context, infoHash string, trackers []string) (store.Health, error) {
	ih := infohash.FromHexString(infoHash)
	out := store.Health{At: time.Now().UTC()}
	var got bool

	if s, l, c, ok := p.scrapeTrackers(ctx, ih, trackers); ok {
		out.Seeders, out.Leechers, out.Completed = s, l, c
		got = true
	}
	if p.dht != nil {
		if n, err := p.dhtPeers(ctx, ih); err == nil {
			out.DHTPeers = n
			got = true
		}
	}
	if !got {
		return store.Health{}, errors.New("health: no tracker or dht data")
	}
	return out, nil
}

func (p *Prober) scrapeTrackers(ctx context.Context, ih infohash.T, trackers []string) (int, int, int, bool) {
	var (
		mu                  sync.Mutex
		bestS, bestL, bestC int
		ok                  bool
		wg                  sync.WaitGroup
	)
	for _, u := range trackers {
		if !supportedTracker(u) {
			continue
		}
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			s, l, c, err := scrapeOne(ctx, u, ih, p.trackerTimeout)
			if err != nil {
				return
			}
			mu.Lock()
			if s > bestS {
				bestS = s
			}
			if l > bestL {
				bestL = l
			}
			if c > bestC {
				bestC = c
			}
			ok = true
			mu.Unlock()
		}(u)
	}
	wg.Wait()
	return bestS, bestL, bestC, ok
}

func scrapeOne(ctx context.Context, url string, ih infohash.T, timeout time.Duration) (int, int, int, error) {
	cl, err := tracker.NewClient(url, tracker.NewClientOpts{})
	if err != nil {
		return 0, 0, 0, err
	}
	defer cl.Close()

	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resp, err := cl.Scrape(cctx, []infohash.T{ih})
	if err != nil {
		return 0, 0, 0, err
	}
	if len(resp) == 0 {
		return 0, 0, 0, errors.New("empty scrape response")
	}
	r := resp[0]
	return int(r.Seeders), int(r.Leechers), int(r.Completed), nil
}

func (p *Prober) dhtPeers(ctx context.Context, ih infohash.T) (int, error) {
	a, err := p.dht.Announce([20]byte(ih), 0, false)
	if err != nil {
		return 0, err
	}
	defer a.Close()

	cctx, cancel := context.WithTimeout(ctx, p.dhtTimeout)
	defer cancel()

	seen := map[string]struct{}{}
	for {
		select {
		case <-cctx.Done():
			return len(seen), nil
		case <-a.Finished():
			return len(seen), nil
		case pv, open := <-a.Peers:
			if !open {
				return len(seen), nil
			}
			for _, peer := range pv.Peers {
				seen[peer.String()] = struct{}{}
			}
		}
	}
}

func supportedTracker(u string) bool {
	return strings.HasPrefix(u, "udp://") ||
		strings.HasPrefix(u, "http://") ||
		strings.HasPrefix(u, "https://")
}
