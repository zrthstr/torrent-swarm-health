package health

import (
	"context"
	"errors"

	"github.com/zrthstr/torrent-swarm-health/internal/store"
)

var ErrNotImplemented = errors.New("health: probing not wired yet (anacrolix tracker + dht)")

type Prober interface {
	Probe(ctx context.Context, infoHash string, trackers []string) (store.Health, error)
}

type StubProber struct{}

func NewStub() *StubProber { return &StubProber{} }

func (StubProber) Probe(_ context.Context, _ string, _ []string) (store.Health, error) {
	return store.Health{}, ErrNotImplemented
}
